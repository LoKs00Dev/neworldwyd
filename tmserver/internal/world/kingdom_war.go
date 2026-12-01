package world

// Generators of the two kingdom-war towers (Basedef.h:465-466).
const (
	KingdomWarBlueTower = 4236
	KingdomWarRedTower  = 4237
)

// IsKingdomWarGenerator reports a block the kingdom war alone spawns.
func IsKingdomWarGenerator(idx int) bool {
	return idx == KingdomWarBlueTower || idx == KingdomWarRedTower
}
