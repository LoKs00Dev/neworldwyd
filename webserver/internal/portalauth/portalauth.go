// Package portalauth makes the web-api prove that each call comes from the
// portal (issue #369). Without it the gRPC edge trusts whoever reaches it: the
// RPCs take account and moderator ids straight from the request body, and the
// Railway deployment exposes the service publicly without a client certificate.
//
// The portal signs, per call, a short-lived assertion bound to the gRPC method
// and sends it in the "x-wyd-portal-assertion" metadata header. The token has
// the play-code format (internal/playcode): base64url(JSON claims) "."
// base64url(HMAC-SHA256(secret, Label + payload)), with its own Label so a
// play-code assertion can never pass as a web-api one, or the reverse.
//
// It is opt-in (NWYD_WEB_API_SECRET): until the portal signs its calls the
// interceptor stays off and the service behaves as before.
package portalauth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const (
	// Header is the gRPC metadata key carrying the assertion.
	Header = "x-wyd-portal-assertion"
	// Label domain-separates web-api assertions from the other HMAC tokens
	// signed with the portal's secrets.
	Label = "wyd-web-api.v1."
	// MinSecretLength is the minimum NWYD_WEB_API_SECRET length.
	MinSecretLength = 32

	maxAssertionBytes = 2048
	maxAssertionLife  = 2 * time.Minute
	clockSkew         = 30 * time.Second
	maxSeen           = 65536
)

// Claims is one signed call. Sub names the caller as the portal sees it (its
// session's account id, or "portal" for server-side jobs); Mth is the full
// gRPC method ("/web.v1.DonateAdminService/CreditDonateBalance"), so a
// token captured for one RPC cannot be spent on another.
type Claims struct {
	Sub string `json:"sub"`
	Mth string `json:"mth"`
	Iat int64  `json:"iat"`
	Exp int64  `json:"exp"`
	Jti string `json:"jti"`
}

// Sign encodes claims as a token. The portal does this; it lives here for the
// tests and for Go callers (tools, smoke tests).
func Sign(secret []byte, c Claims) string {
	b, err := json.Marshal(c)
	if err != nil {
		panic(err) // Claims holds only strings and ints
	}
	payload := base64.RawURLEncoding.EncodeToString(b)
	return payload + "." + base64.RawURLEncoding.EncodeToString(mac(secret, payload))
}

func mac(secret []byte, payload string) []byte {
	m := hmac.New(sha256.New, secret)
	m.Write([]byte(Label + payload))
	return m.Sum(nil)
}

// Verifier checks assertions and refuses a jti seen before. It is safe for
// concurrent use (gRPC serves calls on many goroutines).
type Verifier struct {
	secret []byte
	now    func() time.Time

	mu   sync.Mutex
	seen map[string]time.Time // jti -> expiry
}

// NewVerifier returns a Verifier, or nil when the secret is too short.
func NewVerifier(secret string) *Verifier {
	if len(secret) < MinSecretLength {
		return nil
	}
	return &Verifier{secret: []byte(secret), now: time.Now, seen: map[string]time.Time{}}
}

// Verify validates token for method and consumes its jti. The error text is
// safe to log; the token itself never is.
func (v *Verifier) Verify(token, method string) (Claims, error) {
	if token == "" || len(token) > maxAssertionBytes {
		return Claims{}, errors.New("missing or oversized assertion")
	}
	payload, sig, ok := strings.Cut(token, ".")
	if !ok || strings.Contains(sig, ".") {
		return Claims{}, errors.New("malformed assertion")
	}
	got, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil || !hmac.Equal(got, mac(v.secret, payload)) {
		return Claims{}, errors.New("bad signature")
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	var c Claims
	if err != nil || json.Unmarshal(raw, &c) != nil {
		return Claims{}, errors.New("malformed payload")
	}
	now := v.now()
	switch {
	case c.Sub == "" || len(c.Sub) > 64:
		return Claims{}, errors.New("bad subject")
	case c.Mth != method:
		return Claims{}, errors.New("assertion for another method")
	case len(c.Jti) < 16 || len(c.Jti) > 64:
		return Claims{}, errors.New("bad jti")
	case c.Exp <= c.Iat || time.Duration(c.Exp-c.Iat)*time.Second > maxAssertionLife:
		return Claims{}, errors.New("bad lifetime")
	case now.Add(clockSkew).Unix() < c.Iat:
		return Claims{}, errors.New("issued in the future")
	case now.Add(-clockSkew).Unix() >= c.Exp:
		return Claims{}, errors.New("expired")
	}

	v.mu.Lock()
	defer v.mu.Unlock()
	if _, used := v.seen[c.Jti]; used {
		return Claims{}, errors.New("replayed")
	}
	if len(v.seen) >= maxSeen {
		for jti, exp := range v.seen {
			if now.Add(-clockSkew).After(exp) {
				delete(v.seen, jti)
			}
		}
		if len(v.seen) >= maxSeen {
			return Claims{}, errors.New("replay cache full")
		}
	}
	v.seen[c.Jti] = time.Unix(c.Exp, 0)
	return c, nil
}

type claimsKey struct{}

// FromContext returns the verified claims of the current call, when the
// interceptor is on. Handlers can use it to stop trusting ids in the body.
func FromContext(ctx context.Context) (Claims, bool) {
	c, ok := ctx.Value(claimsKey{}).(Claims)
	return c, ok
}

// Logf reports a refused call; nil drops the reports.
type Logf func(method, reason string)

func (v *Verifier) check(ctx context.Context, method string, logf Logf) (context.Context, error) {
	var token string
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		if vals := md.Get(Header); len(vals) == 1 {
			token = vals[0]
		}
	}
	c, err := v.Verify(token, method)
	if err != nil {
		if logf != nil {
			logf(method, err.Error())
		}
		// One opaque status for every failure: the reason is only logged.
		return nil, status.Error(codes.Unauthenticated, "portal assertion required")
	}
	return context.WithValue(ctx, claimsKey{}, c), nil
}

// UnaryInterceptor rejects unary calls without a valid assertion.
func (v *Verifier) UnaryInterceptor(logf Logf) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		ctx, err := v.check(ctx, info.FullMethod, logf)
		if err != nil {
			return nil, err
		}
		return handler(ctx, req)
	}
}

// StreamInterceptor rejects streaming calls without a valid assertion.
func (v *Verifier) StreamInterceptor(logf Logf) grpc.StreamServerInterceptor {
	return func(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		ctx, err := v.check(ss.Context(), info.FullMethod, logf)
		if err != nil {
			return err
		}
		return handler(srv, &claimsStream{ServerStream: ss, ctx: ctx})
	}
}

type claimsStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (s *claimsStream) Context() context.Context { return s.ctx }
