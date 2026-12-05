package world

// The arena fight beside Azran (kingdom guards against Espectro, NPCGener blocks
// 4853-4888, all MinuteGenerate -1). The legacy boot spawns none of them (only
// Kefra, Server.cpp WinMain), so they exist only if a GM generates them.
const (
	eventArenaFirst = 4853
	eventArenaLast  = 4888
)

// IsEventArenaGenerator reports a block that must not spawn or respawn on its own.
func IsEventArenaGenerator(idx int) bool {
	return idx >= eventArenaFirst && idx <= eventArenaLast
}
