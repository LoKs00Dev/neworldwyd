package world

// The arena fight beside Azran (kingdom guards against Espectro, NPCGener blocks
// 4853-4888, all MinuteGenerate -1). The legacy boot spawns none of them (only
// Kefra, Server.cpp WinMain), so they exist only if a GM generates them.
const (
	eventArenaFirst = 4853
	eventArenaLast  = 4888
)

// strayKrillGen is a level-8 Krill placed inside Kefra's room (2352,3919, same
// spot as a Mago_Negro). Like the arena, the legacy never generates it.
const strayKrillGen = 395

// IsEventArenaGenerator reports a block that must not spawn or respawn on its
// own: the arena, plus the stray Krill.
func IsEventArenaGenerator(idx int) bool {
	return idx == strayKrillGen || idx >= eventArenaFirst && idx <= eventArenaLast
}
