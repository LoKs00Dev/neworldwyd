//go:build integration

package store

import (
	"context"
	"errors"
	"testing"
)

func TestSaveGuildCitizen(t *testing.T) {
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
	if err := s.SaveGuildCitizen(ctx, 7, 2); err != nil {
		t.Fatalf("save: %v", err)
	}
	var citizen int
	if err := pool.QueryRow(ctx, `SELECT citizen FROM guild WHERE id = 7`).Scan(&citizen); err != nil || citizen != 2 {
		t.Fatalf("citizen = %d err %v, want 2", citizen, err)
	}
	if err := s.SaveGuildCitizen(ctx, 8, 2); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing guild err = %v, want ErrNotFound", err)
	}
}
