package world

// IsColiseumGenerator reports a Coliseum wave block (NPCGener 0-2 at GuildHour,
// 5-7 at NewbieHour). Only the daily event spawns them; the legacy minute timer
// skips them too (ProcessSecMinTimer.cpp:2720).
func IsColiseumGenerator(idx int) bool {
	return idx >= 0 && idx <= 7 && idx != 3 && idx != 4
}
