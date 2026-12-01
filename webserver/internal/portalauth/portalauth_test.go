package portalauth

import (
	"context"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const (
	testSecret = "0123456789abcdef0123456789abcdef"
	testMethod = "/web.v1.DonateAdminService/CreditDonateBalance"
)

func testVerifier(now time.Time) *Verifier {
	v := NewVerifier(testSecret)
	v.now = func() time.Time { return now }
	return v
}

func claims(now time.Time, jti string) Claims {
	return Claims{Sub: "portal", Mth: testMethod, Iat: now.Unix(), Exp: now.Add(time.Minute).Unix(), Jti: jti}
}

func TestNewVerifierRejectsShortSecret(t *testing.T) {
	if NewVerifier(strings.Repeat("x", MinSecretLength-1)) != nil {
		t.Fatal("short secret accepted")
	}
}

func TestVerify(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	good := claims(now, "jti-0123456789abcdef")
	tests := []struct {
		name    string
		token   func() string
		method  string
		wantErr string
	}{
		{name: "valid", token: func() string { return Sign([]byte(testSecret), good) }, method: testMethod},
		{name: "missing", token: func() string { return "" }, method: testMethod, wantErr: "missing"},
		{name: "wrong secret", token: func() string { return Sign([]byte(strings.Repeat("y", 32)), good) },
			method: testMethod, wantErr: "bad signature"},
		{name: "other method", token: func() string { return Sign([]byte(testSecret), good) },
			method: "/web.v1.AccountWebService/CreateAccount", wantErr: "another method"},
		{name: "expired", token: func() string {
			c := claims(now.Add(-10*time.Minute), "jti-expired-0123456")
			return Sign([]byte(testSecret), c)
		}, method: testMethod, wantErr: "expired"},
		{name: "too long lived", token: func() string {
			c := good
			c.Exp = now.Add(time.Hour).Unix()
			return Sign([]byte(testSecret), c)
		}, method: testMethod, wantErr: "bad lifetime"},
		{name: "short jti", token: func() string {
			c := good
			c.Jti = "short"
			return Sign([]byte(testSecret), c)
		}, method: testMethod, wantErr: "bad jti"},
		{name: "play-code label does not pass", token: func() string {
			// Same format, other label: a token for the play-code endpoint.
			tok := Sign([]byte(testSecret), good)
			payload, _, _ := strings.Cut(tok, ".")
			return payload + ".AAAA"
		}, method: testMethod, wantErr: "bad signature"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := testVerifier(now)
			_, err := v.Verify(tt.token(), tt.method)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("Verify: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("Verify err = %v, want %q", err, tt.wantErr)
			}
		})
	}
}

func TestVerifyRefusesReplay(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	v := testVerifier(now)
	tok := Sign([]byte(testSecret), claims(now, "jti-replay-0123456789"))
	if _, err := v.Verify(tok, testMethod); err != nil {
		t.Fatalf("first use: %v", err)
	}
	if _, err := v.Verify(tok, testMethod); err == nil || !strings.Contains(err.Error(), "replayed") {
		t.Fatalf("second use err = %v, want replayed", err)
	}
}

func TestUnaryInterceptor(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	v := testVerifier(now)
	var logged []string
	icpt := v.UnaryInterceptor(func(_, reason string) { logged = append(logged, reason) })
	info := &grpc.UnaryServerInfo{FullMethod: testMethod}
	handler := func(ctx context.Context, _ any) (any, error) {
		c, ok := FromContext(ctx)
		if !ok || c.Sub != "portal" {
			t.Errorf("claims in handler = %+v, %v", c, ok)
		}
		return "ok", nil
	}

	if _, err := icpt(context.Background(), nil, info, handler); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("no header: err = %v, want Unauthenticated", err)
	}
	if len(logged) != 1 {
		t.Fatalf("refusal not logged: %v", logged)
	}

	tok := Sign([]byte(testSecret), claims(now, "jti-unary-0123456789"))
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(Header, tok))
	got, err := icpt(ctx, nil, info, handler)
	if err != nil || got != "ok" {
		t.Fatalf("signed call = %v, %v", got, err)
	}
}
