package main

import (
	"context"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/dbclient"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// secondaryStore is the dbServer adapter of channel 2. The city, Kefra, tower,
// castle and guild fame rows are one per server, so only channel 1 writes them;
// a write from here would overwrite it with this channel's stale copy.
type secondaryStore struct{ *dbclient.Client }

func (secondaryStore) SaveKefraState(context.Context, world.KefraState) error           { return nil }
func (secondaryStore) SaveGuildZone(context.Context, world.GuildZone) error             { return nil }
func (secondaryStore) SaveGuildTowerState(context.Context, world.GuildTowerState) error { return nil }
func (secondaryStore) SaveCastleQuestState(context.Context, world.CastleQuestState) error {
	return nil
}
func (secondaryStore) SaveGuildFame(context.Context, uint16, int32) error { return nil }
