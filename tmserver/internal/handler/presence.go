package handler

// Two channels are two tmServers over one database, and the duplicate-login rule
// (refuseDuplicateLogin) only sees its own world. Before finishing a login, each
// channel asks the other over the internal network whether it holds the account.
// The legacy did this in DBSrv, which every channel server talked to.

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

const (
	peerTimeout = 3 * time.Second
	// peerClaimTTL outlives the slowest login (10 s context), so a claim whose
	// session dropped mid-login expires by itself.
	peerClaimTTL = 12 * time.Second
)

// loginWithPeer runs a login off the loop, gated by the other channel. When the
// peer is free, the account's rows are read again: the peer may have finished
// saving them after the first read. It does not call AccountLogin twice because
// the web client's one-time play code would already be spent.
func loginWithPeer(ctx context.Context, p world.Persistence, peer, name, pass string) (world.LoginOutcome, error) {
	out, err := p.AccountLogin(ctx, name, pass)
	if err != nil || out.Result != world.LoginOK || peer == "" {
		return out, err
	}
	held, err := askPeer(ctx, peer, name, out.AccountID)
	if err != nil {
		return out, err
	}
	if held {
		out.Result = world.LoginAlreadyPlaying
		return out, nil
	}
	if out.Characters, err = p.ListCharacters(ctx, out.AccountID); err != nil {
		return out, err
	}
	if out.Cargo, err = p.LoadCargo(ctx, out.AccountID); err != nil {
		return out, err
	}
	out.PendingDeliveries, err = p.ListPendingDeliveries(ctx, out.AccountID)
	return out, err
}

// askPeer reports whether the other channel holds the account. A peer that is not
// running (refused connection, unknown host) holds nothing; any other failure is
// an error, so a hung peer blocks logins instead of allowing a second one.
func askPeer(ctx context.Context, peer, name string, accountID int64) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, peerTimeout)
	defer cancel()
	q := url.Values{"name": {name}, "id": {strconv.FormatInt(accountID, 10)}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, peer+"/claim?"+q.Encode(), nil)
	if err != nil {
		return false, err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		var op *net.OpError
		if errors.As(err, &op) && op.Op == "dial" && !op.Timeout() {
			return false, nil
		}
		return false, err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusNoContent:
		return false, nil
	case http.StatusConflict:
		return true, nil
	}
	return false, errors.New("peer channel: " + res.Status)
}

// PeerHandler answers the other channel's question: 409 when this channel holds
// the account (the old session is told and closed, which saves it), 204 when free.
func (d *Dispatcher) PeerHandler(w *world.World) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /claim", func(rw http.ResponseWriter, r *http.Request) {
		name := r.URL.Query().Get("name")
		id, err := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
		if err != nil || name == "" || id <= 0 {
			rw.WriteHeader(http.StatusBadRequest)
			return
		}
		reply := make(chan bool, 1)
		w.GoDetached(func() func(*world.World) {
			return func(w *world.World) { reply <- d.releaseForPeer(w, name, id) }
		})
		select {
		case held := <-reply:
			if held {
				rw.WriteHeader(http.StatusConflict)
				return
			}
			rw.WriteHeader(http.StatusNoContent)
		case <-time.After(peerTimeout):
			rw.WriteHeader(http.StatusServiceUnavailable)
		}
	})
	return mux
}

// releaseForPeer is refuseDuplicateLogin seen from the other channel. Loop-only.
func (d *Dispatcher) releaseForPeer(w *world.World, name string, accountID int64) bool {
	if old := w.SessionByAccount(accountID, nil); old != nil {
		d.log.Info("account login on the other channel, closing this session", "conn", old.Conn, "account", name)
		d.sendClientMessage(w, old, accountFromOthers)
		w.Kick(old)
		return true
	}
	return w.AccountSaving(accountID) || d.now().Sub(d.peerClaims[name]) < peerClaimTTL
}
