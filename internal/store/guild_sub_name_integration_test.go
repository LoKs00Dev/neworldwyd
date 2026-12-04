//go:build integration

package store

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/internal/domain"
)

// The sub-guild name survives a reload and disappears with the membership.
func TestGuildSubName(t *testing.T) {
	s, ctx := freshStore(t)
	acc, err := s.SaveAccount(ctx, domain.Account{
		Name: "sub", PassHash: "$argon2id$hash",
		Characters: []domain.Character{
			{Slot: 0, Name: "Boss", Coin: 300_000_000},
			{Slot: 1, Name: "Mate"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO guild(id, name, clan, citizen) VALUES (1, 'G', 7, 1)`); err != nil {
		t.Fatal(err)
	}
	if err := s.SetGuildMember(ctx, acc, 0, "Boss", 1, 9); err != nil {
		t.Fatal(err)
	}
	if err := s.SetGuildMember(ctx, acc, 1, "Mate", 1, 0); err != nil {
		t.Fatal(err)
	}
	level, err := s.PromoteGuildMember(ctx, 1, acc, 0, acc, 1, 100_000_000, "Aguias")
	if err != nil || level != 6 {
		t.Fatalf("promote: level %d err %v", level, err)
	}
	names := func() [3]string {
		t.Helper()
		guilds, err := s.ListGuilds(ctx)
		if err != nil || len(guilds) != 1 {
			t.Fatalf("list: %v %v", guilds, err)
		}
		return guilds[0].SubNames
	}
	if got := names(); got != [3]string{"Aguias", "", ""} {
		t.Fatalf("sub names = %q", got)
	}
	if err := s.LeaveGuild(ctx, acc, 1); err != nil {
		t.Fatal(err)
	}
	if got := names(); got != [3]string{} {
		t.Fatalf("after leave = %q", got)
	}
}
