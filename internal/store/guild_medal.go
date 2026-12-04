package store

import (
	"context"
	"fmt"
)

// NextGuildMedal reserves the next Medalha do Mestre serial: it returns the
// current counter and advances it, restarting at 2048 after 4095
// (_MSG_Buy.cpp:222-231). The row lock keeps serials unique across channels.
func (s *Store) NextGuildMedal(ctx context.Context) (uint16, error) {
	var serial int32
	err := s.pool.QueryRow(ctx, `
		WITH cur AS (SELECT counter FROM guild_medal_counter WHERE id = 1 FOR UPDATE)
		UPDATE guild_medal_counter g
		   SET counter = CASE WHEN cur.counter >= 4095 THEN 2048 ELSE cur.counter + 1 END
		  FROM cur WHERE g.id = 1
		RETURNING cur.counter`).Scan(&serial)
	if err != nil {
		return 0, fmt.Errorf("store: next guild medal: %w", err)
	}
	return uint16(serial), nil
}
