package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAskPeer(t *testing.T) {
	status := http.StatusNoContent
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { rw.WriteHeader(status) }))
	defer srv.Close()
	for _, tc := range []struct {
		status  int
		held    bool
		wantErr bool
	}{
		{http.StatusNoContent, false, false},
		{http.StatusConflict, true, false},
		{http.StatusServiceUnavailable, false, true},
	} {
		status = tc.status
		held, err := askPeer(context.Background(), srv.URL, "a", 1)
		if held != tc.held || (err != nil) != tc.wantErr {
			t.Errorf("status %d: held %v err %v", tc.status, held, err)
		}
	}
	// A channel that is not running holds nothing.
	if held, err := askPeer(context.Background(), "http://127.0.0.1:1", "a", 1); held || err != nil {
		t.Errorf("peer down: held %v err %v", held, err)
	}
}
