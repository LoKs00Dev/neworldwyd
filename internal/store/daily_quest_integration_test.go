//go:build integration

package store

import (
	"context"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/internal/domain"
)

func TestDailyQuestRoundTrip(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	resetTestSchema(ctx, pool)
	if err := Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	var acc int64
	if err := pool.QueryRow(ctx, `INSERT INTO account(name, pass_hash) VALUES ('quester', 'x') RETURNING id`).Scan(&acc); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	s := New(pool)
	if _, err := s.CreateCharacter(ctx, acc, domain.Character{Slot: 0, Name: "Quester", SkillBar: domain.EmptySkillBar(), ShortSkill: domain.EmptyShortSkill()}); err != nil {
		t.Fatalf("create character: %v", err)
	}
	ch, err := s.LoadCharacter(ctx, acc, 0)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if ch.DailyQuest == nil || *ch.DailyQuest != (domain.DailyQuest{}) {
		t.Fatalf("fresh quest = %+v", ch.DailyQuest)
	}
	want := domain.DailyQuest{Index: 3, LastTime: 1_800_000_000, Counts: [3]int16{4, 5, 6}}
	ch.DailyQuest = &want
	if err := s.SaveCharacter(ctx, acc, ch); err != nil {
		t.Fatalf("save: %v", err)
	}
	// A save without quest data must not wipe it.
	ch.DailyQuest = nil
	if err := s.SaveCharacter(ctx, acc, ch); err != nil {
		t.Fatalf("save without quest: %v", err)
	}
	got, err := s.LoadCharacter(ctx, acc, 0)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if got.DailyQuest == nil || *got.DailyQuest != want {
		t.Errorf("quest = %+v, want %+v", got.DailyQuest, want)
	}
}
