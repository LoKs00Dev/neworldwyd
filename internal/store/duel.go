package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/LoKs00Dev/neworldwyd/internal/domain"
)

// RecordDuelResult increments the winner's wins and the loser's losses in
// character_pvp_stats, upserting a row if the character has never dueled
// before (issue #118). Each side is keyed by (account_id, slot) when
// AccountID is set; a bare name is ambiguous (Arch/Mortal twins share it) and
// is only the fallback. Both increments happen in one transaction; if either
// side does not resolve to exactly one character the whole result is dropped
// (ErrNotFound) rather than recording a lopsided half-result.
func (s *Store) RecordDuelResult(ctx context.Context, winner, loser domain.Duelist) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		if err := bumpDuel(ctx, tx, winner, "wins"); err != nil {
			return err
		}
		return bumpDuel(ctx, tx, loser, "losses")
	})
}

// bumpDuel adds 1 to column (wins or losses, a fixed literal) for one side.
func bumpDuel(ctx context.Context, tx pgx.Tx, who domain.Duelist, column string) error {
	where, args := `name = $1`, []any{who.Name}
	if who.AccountID != 0 {
		where, args = `account_id = $1 AND slot = $2`, []any{who.AccountID, who.Slot}
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM character WHERE `+where, args...).Scan(&n); err != nil {
		return fmt.Errorf("store: record duel result %+v (%s): %w", who, column, err)
	}
	if n != 1 {
		return fmt.Errorf("store: record duel result: %w: character %+v matches %d rows", ErrNotFound, who, n)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO character_pvp_stats (character_id, `+column+`, updated_at)
		SELECT id, 1, now() FROM character WHERE `+where+`
		ON CONFLICT (character_id) DO UPDATE
		SET `+column+` = character_pvp_stats.`+column+` + 1, updated_at = now()`, args...); err != nil {
		return fmt.Errorf("store: record duel result %+v (%s): %w", who, column, err)
	}
	return nil
}

// ListDuelRanking returns the persisted duel win/loss leaderboard in ranking
// order (most wins first), mirroring ListExpRanking.
func (s *Store) ListDuelRanking(ctx context.Context, limit, offset int) ([]domain.DuelRankingEntry, int, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT c.name, c.class, c.clan, c.guild_id, p.wins, p.losses, count(*) OVER()
		  FROM character_pvp_stats p
		  JOIN character c ON c.id = p.character_id
		 ORDER BY p.wins DESC, p.losses ASC, c.name ASC
		 LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("store: list duel ranking: %w", err)
	}
	defer rows.Close()

	entries := make([]domain.DuelRankingEntry, 0, limit)
	total := 0
	for rows.Next() {
		var e domain.DuelRankingEntry
		if err := rows.Scan(&e.Name, &e.Class, &e.Clan, &e.GuildID, &e.Wins, &e.Losses, &total); err != nil {
			return nil, 0, fmt.Errorf("store: scan duel ranking: %w", err)
		}
		entries = append(entries, e)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("store: list duel ranking: %w", err)
	}
	total, err = fallbackTotal(ctx, len(entries), offset, total, s.countDuelRanking)
	if err != nil {
		return nil, 0, err
	}
	return entries, total, nil
}

func (s *Store) countDuelRanking(ctx context.Context) (int, error) {
	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM character_pvp_stats`).Scan(&total); err != nil {
		return 0, fmt.Errorf("store: count duel ranking: %w", err)
	}
	return total, nil
}
