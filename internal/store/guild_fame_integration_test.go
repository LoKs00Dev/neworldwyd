//go:build integration

package store

import (
	"context"
	"errors"
	"testing"
)

func TestSaveGuildFame(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	resetTestSchema(ctx, pool)
	if err := Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO guild(id, name, clan, fame, citizen) VALUES (7, 'G', 7, 0, 1)`); err != nil {
		t.Fatalf("insert guild: %v", err)
	}
	s := New(pool)
	if err := s.SaveGuildFame(ctx, 7, 250); err != nil {
		t.Fatalf("save: %v", err)
	}
	var fame int
	if err := pool.QueryRow(ctx, `SELECT fame FROM guild WHERE id = 7`).Scan(&fame); err != nil || fame != 250 {
		t.Fatalf("fame = %d err %v, want 250", fame, err)
	}
	if err := s.SaveGuildFame(ctx, 8, 1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing guild err = %v, want ErrNotFound", err)
	}
}
