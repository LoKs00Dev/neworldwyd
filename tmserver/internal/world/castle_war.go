package world

// Generators of the three Noatum war towers (TORRE_NOATUM1-3, Basedef.h:357-359).
const (
	NoatumTower1 = 23
	NoatumTower2 = 24
	NoatumTower3 = 25
)

// IsNoatumTowerGenerator reports a block only the castle war spawns.
func IsNoatumTowerGenerator(idx int) bool {
	return idx >= NoatumTower1 && idx <= NoatumTower3
}
