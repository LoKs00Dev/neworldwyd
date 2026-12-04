//go:build integration

package store

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/internal/migrations"
)

func TestNextGuildMedal(t *testing.T) {
	s, ctx := freshStore(t)
	next := func(want uint16) {
		t.Helper()
		got, err := s.NextGuildMedal(ctx)
		if err != nil || got != want {
			t.Fatalf("serial = %d (err %v), want %d", got, err, want)
		}
	}
	exec := func(sql string) {
		t.Helper()
		if _, err := s.pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	next(1)
	next(2)
	exec("UPDATE guild_medal_counter SET counter = 4095")
	next(4095)
	next(2048) // legacy wrap (_MSG_Buy.cpp:222-231)
	next(2049)
	for _, name := range []string{"0038_guild_medal_counter.down.sql", "0038_guild_medal_counter.up.sql"} {
		sql, err := migrations.FS.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		exec(string(sql))
	}
	next(1)
}
