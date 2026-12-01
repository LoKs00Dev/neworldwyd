package handler

import (
	"fmt"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// EF_VOLATILE 210 chests and coupons (_MSG_UseItem.cpp:5886-6026, 6209-6700):
// one rand()%100 draw picks the reward, the source item loses one unit, and
// the reward goes through PutItem. The legacy reward struct is an
// uninitialized local, so rewards with no effects listed carry stack garbage
// there; here they are clean.
const (
	volCupom     = 210
	itemBauRunas = 3219
)

// cupomTier is one branch of the legacy if/else chain: the reward for draws
// below the exclusive upper bound.
type cupomTier struct {
	below int
	item  world.Item
}

func cupomTiers(below []int, items ...world.Item) []cupomTier {
	out := make([]cupomTier, len(below))
	for i := range below {
		out[i] = cupomTier{below[i], items[i]}
	}
	return out
}

func plainItem(idx int16) world.Item { return world.Item{Index: idx} }

func stackedItem(idx int16, n uint8) world.Item {
	return world.Item{Index: idx, Effects: [3]world.Effect{{Effect: efAmount, Value: n}}}
}

// cupomMount is the Cupom da Montaria mount: EF 28 104, EF 1 20, EF 100 1.
func cupomMount(idx int16) world.Item {
	return world.Item{Index: idx, Effects: [3]world.Effect{{Effect: 28, Value: 104}, {Effect: 1, Value: 20}, {Effect: 100, Value: 1}}}
}

var cupomQuarters = []int{25, 50, 75, 100}

// cupomRewards maps each source item to its draw table, in legacy order.
// The source comments name 1740 Fênix and 1741 Unicórnio while ItemList has
// them the other way round; the indices are what counts.
var cupomRewards = map[int16][]cupomTier{
	3210: cupomTiers([]int{50, 100}, plainItem(1740), plainItem(1741)),                                  // Cupom da Imortalidade
	3211: cupomTiers(cupomQuarters, plainItem(1760), plainItem(1761), plainItem(1762), plainItem(1763)), // Sephirot TK/FM/BM/HT
	3212: cupomTiers(cupomQuarters, plainItem(5334), plainItem(5335), plainItem(5336), plainItem(5337)), // Pedras Secretas
	3213: cupomTiers(cupomQuarters, plainItem(1221), plainItem(1356), plainItem(1506), plainItem(1656)), // Cupom do Peito
	3214: cupomTiers(cupomQuarters, plainItem(1222), plainItem(1357), plainItem(1507), plainItem(1657)), // Cupom da Calça
	3215: cupomTiers(cupomQuarters, plainItem(1223), plainItem(1358), plainItem(1508), plainItem(1658)), // Cupom da Luva
	3216: cupomTiers(cupomQuarters, plainItem(1224), plainItem(1359), plainItem(1509), plainItem(1659)), // Cupom da Bota
	3217: cupomTiers([]int{50, 100}, cupomMount(2388), cupomMount(2387)),                                // Sleipnir / Svadilfari
	3218: cupomTiers([]int{15, 30, 65, 100}, // Âmago
		stackedItem(2400, 20), stackedItem(2411, 20), stackedItem(2400, 10), stackedItem(2411, 10)),
	// Baú de Runas: Sol, Terra, Água, Vento 1..7 (Raidho and Swoilo repeat
	// across elements as in the source), then 13% for three new chests.
	itemBauRunas: cupomTiers(
		[]int{3, 6, 9, 12, 15, 18, 21, 24, 27, 30, 33, 36, 39, 42, 45, 48, 51, 54, 57, 60, 63, 66, 69, 72, 78, 81, 84, 87, 100},
		plainItem(5110), plainItem(5124), plainItem(5117), plainItem(5129), plainItem(5114), plainItem(5125), plainItem(5128),
		plainItem(5131), plainItem(5113), plainItem(5115), plainItem(5116), plainItem(5125), plainItem(5112), plainItem(5114),
		plainItem(5126), plainItem(5127), plainItem(5121), plainItem(5114), plainItem(5125), plainItem(5111), plainItem(5118),
		plainItem(5122), plainItem(5119), plainItem(5132), plainItem(5120), plainItem(5130), plainItem(5133), plainItem(5123),
		stackedItem(itemBauRunas, 3),
	),
}

// cupomReward maps a rand()%100 draw to the reward of source item idx.
func cupomReward(idx int16, rd int) (world.Item, bool) {
	for _, t := range cupomRewards[idx] {
		if rd < t.below {
			return t.item, true
		}
	}
	return world.Item{}, false
}

func isCupom(idx int16) bool {
	_, ok := cupomRewards[idx]
	return ok
}

func (d *Dispatcher) useCupom(w *world.World, s *world.Session, e *world.Entity, src int) {
	idx := e.Carry[src].Index
	reward, _ := cupomReward(idx, w.Rand().Intn(100))
	consumeOneItem(&e.Carry[src])
	d.sendCarry(w, s, e)
	d.newbiePutItem(w, s, e, reward) // PutItem
	d.sendClientMessage(w, s, fmt.Sprintf(msgItemArrived, d.itemNames[int(reward.Index)]))
	w.SaveCharacterThen(s, func(*world.World, *world.Session) {})
	d.log.Info("useitem cupom", "conn", s.Conn, "name", e.Name, "item", idx, "reward", reward.Index)
}
