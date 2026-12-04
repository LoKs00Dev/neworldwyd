package handler

import "github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"

// Kingdom contracts, EF_VOLATILE 41..49 (_MSG_UseItem.cpp "Contratos do reino"):
// summon BaseSummon 28+(vol-41) while the castle war is on. Vol 41..45 belong to
// Hekalotia (clan 7), 46..49 to Akelonia (clan 8).
const (
	volContractLo, volContractHi = 41, 49
	contractSummonBase           = 28
	contractAkeloniaFirst        = 5

	nnOnlySameKingdom     = "Somente para o mesmo Reino."                                  // _NN_Only_same_kingdom (282)
	nnOnlyDuringCastleWar = "Voc\xea pode utilizar isto somente na Guerra entre Castelos." // _NN_Only_when_castle_war (279)
)

func (d *Dispatcher) useKingdomContract(w *world.World, s *world.Session, e *world.Entity, src, vol int) {
	evock := vol - volContractLo
	refusal := ""
	switch {
	case e.Clan != clanHekalotia && e.Clan != clanAkelonia,
		evock < contractAkeloniaFirst && e.Clan == clanAkelonia,
		evock >= contractAkeloniaFirst && e.Clan == clanHekalotia:
		refusal = nnOnlySameKingdom
	case d.castleWar.state == 0:
		refusal = nnOnlyDuringCastleWar
	}
	if refusal != "" {
		d.sendClientMessage(w, s, refusal)
		d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
		return
	}
	// The legacy ignores GenerateSummon's result: the contract is spent either way.
	d.generateSummon(w, s, e, contractSummonBase+evock, 1)
	consumeOneItem(&e.Carry[src])
	d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
}
