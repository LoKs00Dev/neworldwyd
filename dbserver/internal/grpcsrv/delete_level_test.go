package grpcsrv

import (
	"context"
	"testing"

	dbv1 "github.com/LoKs00Dev/neworldwyd/api/db/v1"
	"github.com/LoKs00Dev/neworldwyd/internal/domain"
	"github.com/LoKs00Dev/neworldwyd/internal/store"
)

// A character of level 219 or more cannot be deleted. Extra lock: the legacy check
// is commented out (DBSrv/CFileDB.cpp:1340-1354).
func TestDeleteCharacterLevelGate(t *testing.T) {
	const pw = "letmein"
	for _, tc := range []struct {
		level int32
		want  bool
	}{{218, true}, {219, false}, {399, false}} {
		s := New(&fakeStore{
			byID:  map[int64]store.AccountAuth{1: {ID: 1, PassHash: mustHash(t, pw)}},
			chars: map[int64][]domain.Character{1: {{Slot: 0, Name: "hero", Level: tc.level}}},
		})
		resp, err := s.DeleteCharacter(context.Background(),
			&dbv1.DeleteCharacterRequest{AccountId: 1, Slot: 0, Password: pw})
		if err != nil {
			t.Fatalf("level %d: %v", tc.level, err)
		}
		if resp.GetOk() != tc.want {
			t.Errorf("level %d: deleted = %v, want %v", tc.level, resp.GetOk(), tc.want)
		}
	}
}
