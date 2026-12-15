package world

import (
	"context"

	"github.com/LoKs00Dev/neworldwyd/internal/domain"
)

// KefraState is the persisted weekly boss cycle, independent of client packets.
type KefraState = domain.KefraState

// Guarda_Kefra generators (NPCGener blocks 3517-3530, local addition: absent from
// the legacy source). They follow the boss cycle: spawned with it, replenished
// while it lives, and no longer replaced once it is defeated.
const (
	KefraGuardFirst = 3517
	KefraGuardLast  = 3530
)

// IsKefraGenerator identifies the boss, its four mage recipes and the guards.
func IsKefraGenerator(idx int) bool {
	return idx >= KefraBossGenIndex && idx <= 400 || idx >= KefraGuardFirst && idx <= KefraGuardLast
}

// KefraState returns the loop-owned cycle and whether its initial load completed.
func (w *World) KefraState() (KefraState, bool) { return w.kefraState, w.kefraLoaded }

// SetKefraState publishes a loaded or changed cycle for portals and shutdown.
// Call only from the loop.
func (w *World) SetKefraState(st KefraState) { w.kefraState, w.kefraLoaded = st, true }

// LoadKefraState returns an uninitialized cycle in development mode.
func (NopPersistence) LoadKefraState(context.Context) (KefraState, error) { return KefraState{}, nil }

// SaveKefraState keeps development mode free of durable storage.
func (NopPersistence) SaveKefraState(context.Context, KefraState) error { return nil }
