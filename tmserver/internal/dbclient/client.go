// Package dbclient adapts the dbServer gRPC AccountService (api/db/v1) to the
// world.Persistence port. tmServer's loop/handlers depend only on the port; this
// adapter does the blocking gRPC calls (off the loop via World.Go, or inline at
// shutdown) and maps proto messages to/from the world's types
// (migration-plan.md §3.5).
package dbclient

import (
	"context"
	"fmt"
	"time"

	"google.golang.org/grpc"

	dbv1 "github.com/LoKs00Dev/neworldwyd/api/db/v1"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// Client is a world.Persistence backed by the dbServer.
type Client struct {
	api dbv1.AccountServiceClient
}

// New wraps a gRPC connection as a Persistence backend.
func New(conn grpc.ClientConnInterface) *Client {
	return &Client{api: dbv1.NewAccountServiceClient(conn)}
}

var _ world.Persistence = (*Client)(nil)

// AccountLogin authenticates and, on success, fetches the character-selection
// list so the world can present it immediately.
func (c *Client) AccountLogin(ctx context.Context, name, password string) (world.LoginOutcome, error) {
	resp, err := c.api.AccountLogin(ctx, &dbv1.AccountLoginRequest{
		AccountName:   name,
		Password:      password,
		ClientVersion: int32(protocol.AppVersion),
	})
	if err != nil {
		return world.LoginOutcome{}, fmt.Errorf("dbclient: account login: %w", err)
	}
	out := world.LoginOutcome{
		Result:    loginResultFromProto(resp.GetResult()),
		AccountID: resp.GetAccountId(),
		Role:      resp.GetRole(),
	}
	if out.Result != world.LoginOK {
		return out, nil
	}
	out.Characters, err = c.ListCharacters(ctx, out.AccountID)
	if err != nil {
		return world.LoginOutcome{}, err
	}
	// Load the account-shared cargo in the same off-loop round-trip as the
	// character list — it is account-scoped, so it is fetched once per login.
	out.Cargo, err = c.LoadCargo(ctx, out.AccountID)
	if err != nil {
		return world.LoginOutcome{}, err
	}
	// Fetch the donate web-shop mailbox (issue #34) in the same round-trip too,
	// rather than a second loop re-entry after login completes. A fetch failure
	// here is non-fatal to the login — the mailbox is simply retried next login.
	if pending, err := c.ListPendingDeliveries(ctx, out.AccountID); err == nil {
		out.PendingDeliveries = pending
	}
	return out, nil
}

// ListCharacters fetches the character-selection projection for an account.
func (c *Client) ListCharacters(ctx context.Context, accountID int64) ([]world.CharSummary, error) {
	list, err := c.api.ListCharacters(ctx, &dbv1.ListCharactersRequest{AccountId: accountID})
	if err != nil {
		return nil, fmt.Errorf("dbclient: list characters: %w", err)
	}
	out := make([]world.CharSummary, 0, len(list.GetCharacters()))
	for _, ch := range list.GetCharacters() {
		summary := world.CharSummary{
			Slot:        int(ch.GetSlot()),
			Name:        ch.GetName(),
			Class:       int(ch.GetClass()),
			Level:       int(ch.GetLevel()),
			Exp:         ch.GetExp(),
			GuildID:     uint16(ch.GetGuildId()),
			Coin:        ch.GetCoin(),
			MaxHp:       ch.GetMaxHp(),
			Hp:          ch.GetHp(),
			MaxMp:       ch.GetMaxMp(),
			Mp:          ch.GetMp(),
			Str:         int16(ch.GetStr()),
			Int:         int16(ch.GetInt()),
			Dex:         int16(ch.GetDex()),
			Con:         int16(ch.GetCon()),
			ClassMaster: uint8(ch.GetClassMaster()),
		}
		for _, it := range ch.GetEquip() {
			slot := int(it.GetSlot())
			if slot < 0 || slot >= world.MaxEquip {
				continue
			}
			summary.Equip[slot] = itemFromProto(it)
		}
		out = append(out, summary)
	}
	return out, nil
}

// CreateCharacter creates a character in a free slot.
func (c *Client) CreateCharacter(ctx context.Context, accountID int64, slot int, name string, class int) (bool, error) {
	resp, err := c.api.CreateCharacter(ctx, &dbv1.CreateCharacterRequest{
		AccountId: accountID,
		Slot:      int32(slot),
		Name:      name,
		Class:     int32(class),
	})
	if err != nil {
		return false, fmt.Errorf("dbclient: create character: %w", err)
	}
	return resp.GetOk(), nil
}

// CreateArchCharacter creates an ARCH twin in the first free account slot.
func (c *Client) CreateArchCharacter(ctx context.Context, accountID int64, name string, class, mortalFace, mortalSlot, mortalLevel int) (int, bool, error) {
	resp, err := c.api.CreateArchCharacter(ctx, &dbv1.CreateArchCharacterRequest{
		AccountId:   accountID,
		Name:        name,
		Class:       int32(class),
		MortalFace:  int32(mortalFace),
		MortalSlot:  int32(mortalSlot),
		MortalLevel: int32(mortalLevel),
	})
	if err != nil {
		return 0, false, fmt.Errorf("dbclient: create arch character: %w", err)
	}
	return int(resp.GetSlot()), resp.GetOk(), nil
}

// DeleteCharacter deletes a character after password confirmation.
func (c *Client) DeleteCharacter(ctx context.Context, accountID int64, slot int, _, password string) (bool, error) {
	resp, err := c.api.DeleteCharacter(ctx, &dbv1.DeleteCharacterRequest{
		AccountId: accountID,
		Slot:      int32(slot),
		Password:  password,
	})
	if err != nil {
		return false, fmt.Errorf("dbclient: delete character: %w", err)
	}
	return resp.GetOk(), nil
}

// SetPin sets/changes the account's numeric PIN (hashed argon2id on the dbServer).
func (c *Client) SetPin(ctx context.Context, accountID int64, pin string) (bool, error) {
	resp, err := c.api.SetPin(ctx, &dbv1.SetPinRequest{AccountId: accountID, Pin: pin})
	if err != nil {
		return false, fmt.Errorf("dbclient: set pin: %w", err)
	}
	return resp.GetOk(), nil
}

// VerifyPin checks a numeric PIN against the account's stored hash.
func (c *Client) VerifyPin(ctx context.Context, accountID int64, pin string) (world.PinResult, error) {
	resp, err := c.api.VerifyPin(ctx, &dbv1.VerifyPinRequest{AccountId: accountID, Pin: pin})
	if err != nil {
		return world.PinNoAccount, fmt.Errorf("dbclient: verify pin: %w", err)
	}
	return pinResultFromProto(resp.GetResult()), nil
}

func pinResultFromProto(r dbv1.PinResult) world.PinResult {
	switch r {
	case dbv1.PinResult_PIN_RESULT_OK:
		return world.PinOK
	case dbv1.PinResult_PIN_RESULT_NOT_SET:
		return world.PinNotSet
	case dbv1.PinResult_PIN_RESULT_BAD_PIN:
		return world.PinBadPin
	default:
		return world.PinNoAccount
	}
}

// LoadCharacter loads a character's state for world injection.
func (c *Client) LoadCharacter(ctx context.Context, accountID int64, slot int) (world.CharacterState, error) {
	resp, err := c.api.LoadCharacter(ctx, &dbv1.LoadCharacterRequest{
		AccountId: accountID,
		Slot:      int32(slot),
	})
	if err != nil {
		return world.CharacterState{}, fmt.Errorf("dbclient: load character: %w", err)
	}
	st, err := characterStateFromProto(resp.GetCharacter())
	if err != nil {
		return world.CharacterState{}, fmt.Errorf("dbclient: load character: %w", err)
	}
	return st, nil
}

// SaveOnShutdown persists the world's snapshot of a character.
func (c *Client) SaveOnShutdown(ctx context.Context, save world.CharacterSave) error {
	req := &dbv1.SaveCharacterRequest{
		AccountId: save.AccountID,
		Character: characterSaveToProto(save),
	}
	if c := save.Cargo; c != nil {
		req.Cargo = &dbv1.SaveCargoRequest{AccountId: c.AccountID, CargoCoin: c.Coin, Items: savedItemsToProto(c.Items)}
	}
	_, err := c.api.SaveCharacter(ctx, req)
	if err != nil {
		return fmt.Errorf("dbclient: save character: %w", err)
	}
	return nil
}

// QuoteKingdomCape fetches the database-owned sapphire prices.
func (c *Client) QuoteKingdomCape(ctx context.Context) (world.KingdomCapeQuote, error) {
	resp, err := c.api.QuoteKingdomCape(ctx, &dbv1.QuoteKingdomCapeRequest{})
	if err != nil {
		return world.KingdomCapeQuote{}, fmt.Errorf("dbclient: quote kingdom cape: %w", err)
	}
	return world.KingdomCapeQuote{Revision: resp.GetRevision(), HekalotiaCost: int(resp.GetHekalotiaCost()), AkeloniaCost: int(resp.GetAkeloniaCost())}, nil
}

// PurchaseKingdomCape commits a staged payment and cape at an expected revision.
func (c *Client) PurchaseKingdomCape(ctx context.Context, expectedRevision int64, kingdom uint8, save world.CharacterSave) (world.KingdomCapeQuote, bool, error) {
	resp, err := c.api.PurchaseKingdomCape(ctx, &dbv1.PurchaseKingdomCapeRequest{AccountId: save.AccountID, ExpectedRevision: expectedRevision, Kingdom: int32(kingdom), Character: characterSaveToProto(save)})
	if err != nil {
		return world.KingdomCapeQuote{}, false, fmt.Errorf("dbclient: purchase kingdom cape: %w", err)
	}
	q := resp.GetQuote()
	return world.KingdomCapeQuote{Revision: q.GetRevision(), HekalotiaCost: int(q.GetHekalotiaCost()), AkeloniaCost: int(q.GetAkeloniaCost())}, resp.GetOk(), nil
}

// RedeemDonateItem commits a staged item consumption and donate credit atomically.
func (c *Client) RedeemDonateItem(ctx context.Context, amount int32, save world.CharacterSave) (int32, bool, error) {
	resp, err := c.api.RedeemDonateItem(ctx, &dbv1.RedeemDonateItemRequest{AccountId: save.AccountID, Amount: amount, Character: characterSaveToProto(save)})
	if err != nil {
		return 0, false, fmt.Errorf("dbclient: redeem donate item: %w", err)
	}
	return resp.GetBalance(), resp.GetOk(), nil
}

// DonateBalance reads account.donate_balance.
func (c *Client) DonateBalance(ctx context.Context, accountID int64) (int32, error) {
	resp, err := c.api.DonateBalance(ctx, &dbv1.DonateBalanceRequest{AccountId: accountID})
	if err != nil {
		return 0, fmt.Errorf("dbclient: donate balance: %w", err)
	}
	return resp.GetBalance(), nil
}

// PutInCapsule seals the saved character into a capsule (Selo das Almas).
func (c *Client) PutInCapsule(ctx context.Context, save world.CharacterSave) (int32, bool, error) {
	resp, err := c.api.PutInCapsule(ctx, &dbv1.PutInCapsuleRequest{AccountId: save.AccountID, Character: characterSaveToProto(save)})
	if err != nil {
		return 0, false, fmt.Errorf("dbclient: put in capsule: %w", err)
	}
	return resp.GetCapsuleId(), resp.GetOk(), nil
}

// OutCapsule restores a capsule as a new character of save's account.
func (c *Client) OutCapsule(ctx context.Context, save world.CharacterSave, capsuleID int32, name string) (world.OutCapsuleResult, error) {
	resp, err := c.api.OutCapsule(ctx, &dbv1.OutCapsuleRequest{AccountId: save.AccountID, Character: characterSaveToProto(save), CapsuleId: capsuleID, Name: name})
	if err != nil {
		return world.OutCapsuleNotFound, fmt.Errorf("dbclient: out capsule: %w", err)
	}
	switch resp.GetResult() {
	case dbv1.OutCapsuleResult_OUT_CAPSULE_RESULT_OK:
		return world.OutCapsuleOK, nil
	case dbv1.OutCapsuleResult_OUT_CAPSULE_RESULT_NO_SLOT:
		return world.OutCapsuleNoSlot, nil
	case dbv1.OutCapsuleResult_OUT_CAPSULE_RESULT_NAME_TAKEN:
		return world.OutCapsuleNameTaken, nil
	default:
		return world.OutCapsuleNotFound, nil
	}
}

// CapsuleInfo summarizes a capsule's sealed character as STRUCT_SEALOFSOUL
// (DBSrv/CFileDB.cpp:1687-1704).
func (c *Client) CapsuleInfo(ctx context.Context, capsuleID int32) (world.CapsuleInfo, bool, error) {
	resp, err := c.api.CapsuleInfo(ctx, &dbv1.CapsuleInfoRequest{CapsuleId: capsuleID})
	if err != nil {
		return world.CapsuleInfo{}, false, fmt.Errorf("dbclient: capsule info: %w", err)
	}
	if !resp.GetFound() {
		return world.CapsuleInfo{}, false, nil
	}
	ch := resp.GetCharacter()
	info := world.CapsuleInfo{
		// UNVERIFIED: the legacy sends extra.MortalFace/10, which the rewrite does
		// not store; the active class is the closest stored value.
		MortalClass: ch.GetClass(),
		SubClass:    ch.GetClass(),
		LevelSub:    ch.GetLevel(),
		Str:         ch.GetBaseStr(), Int: ch.GetBaseInt(), Dex: ch.GetBaseDex(), Con: ch.GetBaseCon(),
		ScoreBonus: ch.GetScoreBonus(),
		// shortcut: SkillPoint (MOB.SkillBonus) is re-derived at login and not
		// carried by the proto, so it shows 0; add the field if the tooltip needs it.
		ArchQuest:      ch.GetArchCrystalStage(),
		CelestialQuest: ch.GetCelestialReset(),
		ArcanaQuest:    ch.GetCelestialCircle(),
	}
	if !ch.GetHasBaseScore() {
		info.Str, info.Int, info.Dex, info.Con = ch.GetStr(), ch.GetInt(), ch.GetDex(), ch.GetCon()
	}
	if sheets, err := world.UnmarshalCelestialSheets(ch.GetSaveCelestial()); err == nil {
		info.ClassCele, info.LevelCele = sheets[0].Class, sheets[0].Level
	}
	return info, true, nil
}

// LoadCargo loads the account-shared warehouse (gold + items) for world
// injection. Items are placed positionally into the fixed Cargo array.
func (c *Client) LoadCargo(ctx context.Context, accountID int64) (world.CargoState, error) {
	resp, err := c.api.LoadCargo(ctx, &dbv1.LoadCargoRequest{AccountId: accountID})
	if err != nil {
		return world.CargoState{}, fmt.Errorf("dbclient: load cargo: %w", err)
	}
	st := world.CargoState{AccountID: accountID, Coin: resp.GetCargoCoin()}
	for _, it := range resp.GetItems() {
		slot := int(it.GetSlot())
		if slot < 0 || slot >= world.MaxCargo {
			continue
		}
		st.Items[slot] = world.Item{
			Index: int16(it.GetIndex()),
			Effects: [3]world.Effect{
				{Effect: uint8(it.GetEff1()), Value: uint8(it.GetEffv1())},
				{Effect: uint8(it.GetEff2()), Value: uint8(it.GetEffv2())},
				{Effect: uint8(it.GetEff3()), Value: uint8(it.GetEffv3())},
			},
		}
	}
	return st, nil
}

// SaveCargo persists the account-shared warehouse (replace-all on the dbServer).
func (c *Client) SaveCargo(ctx context.Context, save world.CargoSave) error {
	_, err := c.api.SaveCargo(ctx, &dbv1.SaveCargoRequest{
		AccountId: save.AccountID,
		CargoCoin: save.Coin,
		Items:     savedItemsToProto(save.Items),
	})
	if err != nil {
		return fmt.Errorf("dbclient: save cargo: %w", err)
	}
	return nil
}

// ListPendingDeliveries fetches the account's pending item grants from the
// delivery_queue mailbox (donate web shop, issue #34).
func (c *Client) ListPendingDeliveries(ctx context.Context, accountID int64) ([]world.Delivery, error) {
	resp, err := c.api.ListPendingDeliveries(ctx, &dbv1.ListPendingDeliveriesRequest{AccountId: accountID})
	if err != nil {
		return nil, fmt.Errorf("dbclient: list pending deliveries: %w", err)
	}
	out := make([]world.Delivery, 0, len(resp.GetDeliveries()))
	for _, d := range resp.GetDeliveries() {
		out = append(out, world.Delivery{ID: d.GetId(), Item: itemFromProto(d.GetItem())})
	}
	return out, nil
}

// SaveCargoWithDeliveries persists the cargo and acks the drained mailbox rows in
// one dbServer transaction (the anti-dup boundary for the drain).
func (c *Client) SaveCargoWithDeliveries(ctx context.Context, save world.CargoSave, deliveredIDs, lostIDs []int64) error {
	_, err := c.api.SaveCargoWithDeliveries(ctx, &dbv1.SaveCargoWithDeliveriesRequest{
		AccountId:    save.AccountID,
		CargoCoin:    save.Coin,
		Items:        savedItemsToProto(save.Items),
		DeliveredIds: deliveredIDs,
		LostIds:      lostIDs,
	})
	if err != nil {
		return fmt.Errorf("dbclient: save cargo with deliveries: %w", err)
	}
	return nil
}

// SetAccountBlocked flips account.is_blocked by name (GM ban/unban, issue #122).
func (c *Client) SetAccountBlocked(ctx context.Context, name string, blocked bool, days int) error {
	if _, err := c.api.SetAccountBlocked(ctx, &dbv1.SetAccountBlockedRequest{
		AccountName: name,
		Blocked:     blocked,
		Days:        int32(days),
	}); err != nil {
		return fmt.Errorf("dbclient: set account blocked: %w", err)
	}
	return nil
}

// RecordDuelResult persists a 1v1 duel outcome (issue #118): winnerName's wins
// and loserName's losses are each incremented by one.
func (c *Client) RecordDuelResult(ctx context.Context, winner, loser world.Duelist) error {
	resp, err := c.api.RecordDuelResult(ctx, &dbv1.RecordDuelResultRequest{
		WinnerName: winner.Name, WinnerAccountId: winner.AccountID, WinnerSlot: int32(winner.Slot),
		LoserName: loser.Name, LoserAccountId: loser.AccountID, LoserSlot: int32(loser.Slot),
	})
	if err != nil {
		return fmt.Errorf("dbclient: record duel result: %w", err)
	}
	if !resp.GetOk() {
		return fmt.Errorf("dbclient: record duel result: unknown character (winner=%+v loser=%+v)", winner, loser)
	}
	return nil
}

// CreateGuild allocates a persistent legacy guild id, charges the creation cost,
// and makes the character leader.
func (c *Client) CreateGuild(ctx context.Context, accountID int64, slot int, characterName, guildName string, clan, citizen uint8, serverIndex int, cost int32) (world.GuildRecord, bool, error) {
	resp, err := c.api.CreateGuild(ctx, &dbv1.CreateGuildRequest{
		AccountId:     accountID,
		Slot:          int32(slot),
		CharacterName: characterName,
		GuildName:     guildName,
		Clan:          int32(clan),
		Citizen:       int32(citizen),
		ServerIndex:   int32(serverIndex),
		Cost:          cost,
	})
	if err != nil {
		return world.GuildRecord{}, false, fmt.Errorf("dbclient: create guild: %w", err)
	}
	return guildFromProto(resp.GetGuild()), resp.GetOk(), nil
}

// SetGuildMember persists one character's guild membership/rank.
func (c *Client) SetGuildMember(ctx context.Context, accountID int64, slot int, characterName string, guildID uint16, guildLevel uint8) error {
	resp, err := c.api.SetGuildMember(ctx, &dbv1.SetGuildMemberRequest{
		AccountId:     accountID,
		Slot:          int32(slot),
		CharacterName: characterName,
		GuildId:       uint32(guildID),
		GuildLevel:    int32(guildLevel),
	})
	if err != nil {
		return fmt.Errorf("dbclient: set guild member: %w", err)
	}
	if !resp.GetOk() {
		return fmt.Errorf("dbclient: set guild member rejected")
	}
	return nil
}

// LeaveGuild clears one character's persistent guild membership.
func (c *Client) LeaveGuild(ctx context.Context, accountID int64, slot int) error {
	resp, err := c.api.LeaveGuild(ctx, &dbv1.LeaveGuildRequest{AccountId: accountID, Slot: int32(slot)})
	if err != nil {
		return fmt.Errorf("dbclient: leave guild: %w", err)
	}
	if !resp.GetOk() {
		return fmt.Errorf("dbclient: leave guild rejected")
	}
	return nil
}

// PromoteGuildMember assigns the first available sub-leader rank and charges the
// leader in the same dbServer transaction.
func (c *Client) PromoteGuildMember(ctx context.Context, guildID uint16, leaderAccountID int64, leaderSlot int, accountID int64, slot int, cost int32, subName string) (uint8, bool, error) {
	resp, err := c.api.PromoteGuildMember(ctx, &dbv1.PromoteGuildMemberRequest{
		SubName:         subName,
		GuildId:         uint32(guildID),
		LeaderAccountId: leaderAccountID,
		LeaderSlot:      int32(leaderSlot),
		AccountId:       accountID,
		Slot:            int32(slot),
		Cost:            cost,
	})
	if err != nil {
		return 0, false, fmt.Errorf("dbclient: promote guild member: %w", err)
	}
	return uint8(resp.GetGuildLevel()), resp.GetOk(), nil
}

// TransferGuildLeader persists a guild leadership transfer.
func (c *Client) TransferGuildLeader(ctx context.Context, guildID uint16, oldAccountID int64, oldSlot int, newAccountID int64, newSlot int) error {
	resp, err := c.api.TransferGuildLeader(ctx, &dbv1.TransferGuildLeaderRequest{
		GuildId:      uint32(guildID),
		OldAccountId: oldAccountID,
		OldSlot:      int32(oldSlot),
		NewAccountId: newAccountID,
		NewSlot:      int32(newSlot),
	})
	if err != nil {
		return fmt.Errorf("dbclient: transfer guild leader: %w", err)
	}
	if !resp.GetOk() {
		return fmt.Errorf("dbclient: transfer guild leader rejected")
	}
	return nil
}

// SetGuildRelation persists a directed guild ally/war relation.
func (c *Client) SetGuildRelation(ctx context.Context, guildID, targetGuildID uint16, kind world.GuildRelationKind) error {
	resp, err := c.api.SetGuildRelation(ctx, &dbv1.SetGuildRelationRequest{
		GuildId:       uint32(guildID),
		TargetGuildId: uint32(targetGuildID),
		Kind:          relationKindToProto(kind),
	})
	if err != nil {
		return fmt.Errorf("dbclient: set guild relation: %w", err)
	}
	if !resp.GetOk() {
		return fmt.Errorf("dbclient: set guild relation rejected")
	}
	return nil
}

// ListGuilds loads the guild registry snapshot.
func (c *Client) ListGuilds(ctx context.Context) ([]world.GuildRecord, error) {
	resp, err := c.api.ListGuilds(ctx, &dbv1.ListGuildsRequest{})
	if err != nil {
		return nil, fmt.Errorf("dbclient: list guilds: %w", err)
	}
	out := make([]world.GuildRecord, 0, len(resp.GetGuilds()))
	for _, g := range resp.GetGuilds() {
		out = append(out, guildFromProto(g))
	}
	return out, nil
}

// ListGuildRelations loads every directed guild relation.
func (c *Client) ListGuildRelations(ctx context.Context) ([]world.GuildRelation, error) {
	resp, err := c.api.ListGuildRelations(ctx, &dbv1.ListGuildRelationsRequest{})
	if err != nil {
		return nil, fmt.Errorf("dbclient: list guild relations: %w", err)
	}
	out := make([]world.GuildRelation, 0, len(resp.GetRelations()))
	for _, r := range resp.GetRelations() {
		out = append(out, relationFromProto(r))
	}
	return out, nil
}

// LoadGuildZones loads city/guild-zone state.
func (c *Client) LoadGuildZones(ctx context.Context) ([]world.GuildZone, error) {
	resp, err := c.api.LoadGuildZones(ctx, &dbv1.LoadGuildZonesRequest{})
	if err != nil {
		return nil, fmt.Errorf("dbclient: load guild zones: %w", err)
	}
	out := make([]world.GuildZone, 0, len(resp.GetZones()))
	for _, z := range resp.GetZones() {
		out = append(out, zoneFromProto(z))
	}
	return out, nil
}

// NextGuildMedal reserves one Medalha do Mestre (509) serial.
func (c *Client) NextGuildMedal(ctx context.Context) (uint16, error) {
	resp, err := c.api.NextGuildMedal(ctx, &dbv1.NextGuildMedalRequest{})
	if err != nil {
		return 0, fmt.Errorf("dbclient: next guild medal: %w", err)
	}
	return uint16(resp.GetSerial()), nil
}

// SaveGuildFame records a guild's fame score.
func (c *Client) SaveGuildFame(ctx context.Context, guildID uint16, fame int32) error {
	resp, err := c.api.SaveGuildFame(ctx, &dbv1.SaveGuildFameRequest{GuildId: uint32(guildID), Fame: fame})
	if err != nil {
		return fmt.Errorf("dbclient: save guild fame: %w", err)
	}
	if !resp.GetOk() {
		return fmt.Errorf("dbclient: save guild fame: guild %d not found", guildID)
	}
	return nil
}

// SaveGuildCitizen records the channel a guild belongs to.
func (c *Client) SaveGuildCitizen(ctx context.Context, guildID uint16, citizen uint8) error {
	resp, err := c.api.SaveGuildCitizen(ctx, &dbv1.SaveGuildCitizenRequest{GuildId: uint32(guildID), Citizen: uint32(citizen)})
	if err != nil {
		return fmt.Errorf("dbclient: save guild citizen: %w", err)
	}
	if !resp.GetOk() {
		return fmt.Errorf("dbclient: save guild citizen: guild %d not found", guildID)
	}
	return nil
}

// SaveGuildZone persists one city/guild-zone row.
func (c *Client) SaveGuildZone(ctx context.Context, zone world.GuildZone) error {
	resp, err := c.api.SaveGuildZone(ctx, &dbv1.SaveGuildZoneRequest{Zone: zoneToProto(zone)})
	if err != nil {
		return fmt.Errorf("dbclient: save guild zone: %w", err)
	}
	if !resp.GetOk() {
		return fmt.Errorf("dbclient: save guild zone rejected")
	}
	return nil
}

// LoadGuildTowerState loads the current GTorre owner.
func (c *Client) LoadGuildTowerState(ctx context.Context) (world.GuildTowerState, error) {
	resp, err := c.api.LoadGuildTowerState(ctx, &dbv1.LoadGuildTowerStateRequest{})
	if err != nil {
		return world.GuildTowerState{}, fmt.Errorf("dbclient: load guild tower state: %w", err)
	}
	return towerStateFromProto(resp.GetState()), nil
}

// SaveGuildTowerState persists the current GTorre owner.
func (c *Client) SaveGuildTowerState(ctx context.Context, state world.GuildTowerState) error {
	resp, err := c.api.SaveGuildTowerState(ctx, &dbv1.SaveGuildTowerStateRequest{State: towerStateToProto(state)})
	if err != nil {
		return fmt.Errorf("dbclient: save guild tower state: %w", err)
	}
	if !resp.GetOk() {
		return fmt.Errorf("dbclient: save guild tower state rejected")
	}
	return nil
}

// LoadCastleQuestState loads the current Castle/Zakum quest state.
func (c *Client) LoadCastleQuestState(ctx context.Context) (world.CastleQuestState, error) {
	resp, err := c.api.LoadCastleQuestState(ctx, &dbv1.LoadCastleQuestStateRequest{})
	if err != nil {
		return world.CastleQuestState{}, fmt.Errorf("dbclient: load castle quest state: %w", err)
	}
	return castleQuestStateFromProto(resp.GetState()), nil
}

// SaveCastleQuestState persists the current Castle/Zakum quest state.
func (c *Client) SaveCastleQuestState(ctx context.Context, state world.CastleQuestState) error {
	resp, err := c.api.SaveCastleQuestState(ctx, &dbv1.SaveCastleQuestStateRequest{State: castleQuestStateToProto(state)})
	if err != nil {
		return fmt.Errorf("dbclient: save castle quest state: %w", err)
	}
	if !resp.GetOk() {
		return fmt.Errorf("dbclient: save castle quest state rejected")
	}
	return nil
}

func loginResultFromProto(r dbv1.LoginResult) world.LoginResult {
	switch r {
	case dbv1.LoginResult_LOGIN_RESULT_OK:
		return world.LoginOK
	case dbv1.LoginResult_LOGIN_RESULT_BAD_PASSWORD:
		return world.LoginBadPassword
	case dbv1.LoginResult_LOGIN_RESULT_BLOCKED:
		return world.LoginBlocked
	case dbv1.LoginResult_LOGIN_RESULT_ALREADY_PLAYING:
		return world.LoginAlreadyPlaying
	default:
		return world.LoginNoAccount
	}
}

func guildFromProto(g *dbv1.Guild) world.GuildRecord {
	if g == nil {
		return world.GuildRecord{}
	}
	var subs [3]string
	copy(subs[:], g.GetSubNames())
	return world.GuildRecord{
		SubNames: subs,
		ID:       uint16(g.GetId()),
		Name:     g.GetName(),
		Clan:     uint8(g.GetClan()),
		Fame:     g.GetFame(),
		Citizen:  uint8(g.GetCitizen()),
	}
}

func relationKindToProto(k world.GuildRelationKind) dbv1.GuildRelationKind {
	switch k {
	case world.GuildRelationAlly:
		return dbv1.GuildRelationKind_GUILD_RELATION_KIND_ALLY
	case world.GuildRelationWar:
		return dbv1.GuildRelationKind_GUILD_RELATION_KIND_WAR
	default:
		return dbv1.GuildRelationKind_GUILD_RELATION_KIND_NONE
	}
}

func relationKindFromProto(k dbv1.GuildRelationKind) world.GuildRelationKind {
	switch k {
	case dbv1.GuildRelationKind_GUILD_RELATION_KIND_ALLY:
		return world.GuildRelationAlly
	case dbv1.GuildRelationKind_GUILD_RELATION_KIND_WAR:
		return world.GuildRelationWar
	default:
		return world.GuildRelationNone
	}
}

func relationFromProto(r *dbv1.GuildRelation) world.GuildRelation {
	if r == nil {
		return world.GuildRelation{}
	}
	return world.GuildRelation{
		GuildID:       uint16(r.GetGuildId()),
		TargetGuildID: uint16(r.GetTargetGuildId()),
		Kind:          relationKindFromProto(r.GetKind()),
	}
}

func zoneToProto(z world.GuildZone) *dbv1.GuildZone {
	return &dbv1.GuildZone{
		Zone:           int32(z.Zone),
		ChargeGuild:    uint32(z.ChargeGuild),
		ChallengeGuild: uint32(z.ChallengeGuild),
		Clan:           int32(z.Clan),
		Victory:        int32(z.Victory),
		CityTax:        int32(z.CityTax),
		ChallengeMoney: z.ChallengeMoney,
		TaxVault:       z.TaxVault,
	}
}

func zoneFromProto(z *dbv1.GuildZone) world.GuildZone {
	if z == nil {
		return world.GuildZone{}
	}
	return world.GuildZone{
		Zone:           int(z.GetZone()),
		ChargeGuild:    uint16(z.GetChargeGuild()),
		ChallengeGuild: uint16(z.GetChallengeGuild()),
		Clan:           uint8(z.GetClan()),
		Victory:        uint8(z.GetVictory()),
		CityTax:        uint8(z.GetCityTax()),
		ChallengeMoney: z.GetChallengeMoney(),
		TaxVault:       z.GetTaxVault(),
	}
}

func towerStateToProto(st world.GuildTowerState) *dbv1.GuildTowerState {
	return &dbv1.GuildTowerState{OwnerGuild: uint32(st.OwnerGuild), UpdatedAtUnix: st.UpdatedAtUnix}
}

func towerStateFromProto(st *dbv1.GuildTowerState) world.GuildTowerState {
	if st == nil {
		return world.GuildTowerState{}
	}
	return world.GuildTowerState{OwnerGuild: uint16(st.GetOwnerGuild()), UpdatedAtUnix: st.GetUpdatedAtUnix()}
}

func castleQuestStateToProto(st world.CastleQuestState) *dbv1.CastleQuestState {
	return &dbv1.CastleQuestState{Level: st.Level, TimeLeft: st.TimeLeft, Clear: st.Clear, LeaderName: st.LeaderName}
}

func castleQuestStateFromProto(st *dbv1.CastleQuestState) world.CastleQuestState {
	if st == nil {
		return world.CastleQuestState{}
	}
	return world.CastleQuestState{Level: st.GetLevel(), TimeLeft: st.GetTimeLeft(), Clear: st.GetClear(), LeaderName: st.GetLeaderName()}
}

// characterStateFromProto maps the loaded character to the world injection shape.
//
// UNVERIFIED: the contract (api/db/v1 Character) does not carry the world-entry
// spawn tile (CharacterState.X/Y, distinct from the Gema Estelar SaveX/SaveY
// below) or Master, so those stay zero until the full STRUCT_MOB snapshot is
// captured (PROGRESS Fase 4). Damage and AC are also absent from the contract,
// but the tmServer no longer depends on them: handler.deriveBaseScore rebuilds
// their BaseScore from the legacy creation/level-up rules instead of subtracting
// the equipment from a score that was never stored (issue #232).
//
// The only error is an undecodable save_celestial blob: loading the character
// with blank parked sheets would let the next save overwrite the real ones, so
// the login fails instead (issue #410).
func characterStateFromProto(c *dbv1.Character) (world.CharacterState, error) {
	st := world.CharacterState{
		Slot:               int(c.GetSlot()),
		Name:               c.GetName(),
		Class:              int(c.GetClass()),
		Level:              int(c.GetLevel()),
		Exp:                c.GetExp(),
		HP:                 c.GetHp(),
		MaxHP:              c.GetMaxHp(),
		MP:                 c.GetMp(),
		MaxMP:              c.GetMaxMp(),
		Coin:               c.GetCoin(),
		Clan:               uint8(c.GetClan()),
		GuildID:            uint16(c.GetGuildId()),
		GuildLevel:         uint8(c.GetGuildLevel()),
		Citizen:            uint8(c.GetCitizen()),
		ClassMaster:        uint8(c.GetClassMaster()),
		CelLv40:            uint8(c.GetCelestialLv40()),
		ArchLv355:          uint8(c.GetArchLv355()),
		ArchLv370:          uint8(c.GetArchLv370()),
		MortalLevel:        uint16(c.GetMortalLevel()),
		CelestialArchLevel: uint8(c.GetCelestialArchLevel()),
		ArchCrystalStage:   uint8(c.GetArchCrystalStage()),
		CelLv90:            uint8(c.GetCelestialLv90()),
		CelCircle:          uint8(c.GetCelestialCircle()),
		TerraMistica:       uint8(c.GetMortalTerraMistica()),
		NewbieQuest:        uint8(c.GetMortalNewbie()),
		MolarGargula:       uint8(c.GetMortalMolarGargula()),
		PilulaOrc:          uint8(c.GetMortalPilulaOrc()),
		CelReset:           uint8(c.GetCelestialReset()),
		CelAdd120:          uint8(c.GetCelestialAdd120()),
		CelAdd150:          uint8(c.GetCelestialAdd150()),
		CelAdd180:          uint8(c.GetCelestialAdd180()),
		CelAdd200:          uint8(c.GetCelestialAdd200()),
		CelestialLevel:     int16(c.GetCelestialLevel()),
		SubCelestialLevel:  int16(c.GetSubCelestialLevel()),
		Soul:               uint8(c.GetSoul()),
		Fame:               c.GetFame(),
		KefraTicket:        c.GetKefraTicket(),
		NightmareEntries:   c.GetNightmareEntries(),
		LastNightmareUse:   c.GetLastNightmareUse(),
		PKPoint:            uint8(c.GetPkPoint()),
		Guilty:             uint8(c.GetGuilty()),
		CurKill:            uint8(c.GetCurKill()),
		ExpHold:            c.GetExpHold(),
		TotKill:            uint16(c.GetTotKill()),
		Str:                int16(c.GetStr()),
		Int:                int16(c.GetInt()),
		Dex:                int16(c.GetDex()),
		Con:                int16(c.GetCon()),
		LastCity:           int16(c.GetLastCity()),
		SaveX:              int16(c.GetSaveX()),
		SaveY:              int16(c.GetSaveY()),

		ScoreBonus:      uint16(c.GetScoreBonus()),
		SpecialBonus:    uint16(c.GetSpecialBonus()),
		LearnedSkill:    c.GetLearnedSkill(),
		SecLearnedSkill: c.GetSecLearnedSkill(),
		Magic:           int16(c.GetMagic()),

		HasBase:   c.GetHasBaseScore(),
		BaseStr:   int16(c.GetBaseStr()),
		BaseInt:   int16(c.GetBaseInt()),
		BaseDex:   int16(c.GetBaseDex()),
		BaseCon:   int16(c.GetBaseCon()),
		BaseMaxHP: c.GetBaseMaxHp(),
		BaseMaxMP: c.GetBaseMaxMp(),
	}
	for i, v := range c.GetSpecial() {
		if i >= len(st.BaseSpecial) {
			break
		}
		st.BaseSpecial[i] = int16(v)
	}
	for i, v := range c.GetSkillBar() {
		if i >= len(st.SkillBar) {
			break
		}
		st.SkillBar[i] = uint8(v)
	}
	if q := c.GetDailyQuest(); q != nil {
		st.DailyQuest = &world.DailyQuest{
			Index: int16(q.GetIndex()), LastTime: q.GetLastTime(),
			Counts: [3]int16{int16(q.GetCount1()), int16(q.GetCount2()), int16(q.GetCount3())},
		}
	}
	for i, v := range c.GetShortSkill() {
		if i >= len(st.ShortSkill) {
			break
		}
		st.ShortSkill[i] = uint8(v)
	}
	// The Divine buff persists as an affect row whose Time holds the absolute Unix
	// deadline (DivineEnd); reconstruct it so login can re-apply (captura §B).
	// Every other row is a live buff slot (Time in 8s affect ticks).
	for _, a := range c.GetAffects() {
		if a.GetType() == world.AffectDivine {
			st.DivineEnd = int64(a.GetTime())
			continue
		}
		st.Affects = append(st.Affects, world.Affect{
			Type:  uint8(a.GetType()),
			Value: uint8(a.GetValue()),
			Level: uint16(a.GetLevel()),
			Time:  a.GetTime(),
		})
	}
	for _, it := range c.GetEquip() {
		slot := int(it.GetSlot())
		if slot < 0 || slot >= world.MaxEquip {
			continue
		}
		st.Equip[slot] = itemFromProto(it)
	}
	for _, it := range c.GetCarry() {
		slot := int(it.GetSlot())
		if slot < 0 || slot >= world.MaxCarry {
			continue
		}
		st.Carry[slot] = itemFromProto(it)
	}
	sheets, err := world.UnmarshalCelestialSheets(c.GetSaveCelestial())
	if err != nil {
		return world.CharacterState{}, err
	}
	st.SaveCelestial = sheets
	return st, nil
}

// itemFromProto maps one persisted item to the in-world STRUCT_ITEM shape.
func itemFromProto(it *dbv1.Item) world.Item {
	return world.Item{
		Index: int16(it.GetIndex()),
		Effects: [3]world.Effect{
			{Effect: uint8(it.GetEff1()), Value: uint8(it.GetEffv1())},
			{Effect: uint8(it.GetEff2()), Value: uint8(it.GetEffv2())},
			{Effect: uint8(it.GetEff3()), Value: uint8(it.GetEffv3())},
		},
		ExpiresAt: it.GetExpiresAt(),
	}
}

func characterSaveToProto(s world.CharacterSave) *dbv1.Character {
	c := &dbv1.Character{
		Slot:       int32(s.Slot),
		Class:      int32(s.Class),
		Citizen:    int32(s.Citizen),
		Clan:       int32(s.Clan),
		GuildId:    uint32(s.GuildID),
		GuildLevel: int32(s.GuildLevel),
		Level:      s.Level,
		Exp:        s.Exp,
		Coin:       s.Coin,
		Str:        int32(s.Str),
		Int:        int32(s.Int),
		Dex:        int32(s.Dex),
		Con:        int32(s.Con),
		Hp:         s.HP,
		MaxHp:      s.MaxHP,
		Mp:         s.MP,
		MaxMp:      s.MaxMP,
		LastCity:   int32(s.LastCity),
		SaveX:      int32(s.SaveX),
		SaveY:      int32(s.SaveY),
		Carry:      savedItemsToProto(s.Carry),
		Equip:      savedItemsToProto(s.Equip),

		ScoreBonus:       int32(s.ScoreBonus),
		SpecialBonus:     int32(s.SpecialBonus),
		LearnedSkill:     s.LearnedSkill,
		SecLearnedSkill:  s.SecLearnedSkill,
		Soul:             int32(s.Soul),
		Fame:             s.Fame,
		KefraTicket:      s.KefraTicket,
		NightmareEntries: s.NightmareEntries,
		LastNightmareUse: s.LastNightmareUse,
		// Tier state: class_master (transformations) + the celestial quest gates.
		// The load side never trusted class_master=0 (defaults to MORTAL); saving it
		// here is what makes a tier change survive relog.
		ClassMaster:        int32(s.ClassMaster),
		CelestialLv40:      int32(s.CelLv40),
		ArchLv355:          int32(s.ArchLv355),
		ArchLv370:          int32(s.ArchLv370),
		MortalLevel:        int32(s.MortalLevel),
		CelestialArchLevel: int32(s.CelestialArchLevel),
		ArchCrystalStage:   int32(s.ArchCrystalStage),
		CelestialLv90:      int32(s.CelLv90),
		CelestialCircle:    int32(s.CelCircle),
		// The legacy SaveUser ships the whole STRUCT_MOBEXTRA (Server.cpp:7875), so
		// the AMU_MISTICO flag is saved like every other QuestInfo gate (#401).
		MortalTerraMistica: int32(s.TerraMistica),
		MortalNewbie:       int32(s.NewbieQuest),
		MortalMolarGargula: int32(s.MolarGargula),
		MortalPilulaOrc:    int32(s.PilulaOrc),
		CelestialReset:     int32(s.CelReset),
		CelestialAdd120:    int32(s.CelAdd120),
		CelestialAdd150:    int32(s.CelAdd150),
		CelestialAdd180:    int32(s.CelAdd180),
		CelestialAdd200:    int32(s.CelAdd200),
		CelestialLevel:     int32(s.CelestialLevel),
		SubCelestialLevel:  int32(s.SubCelestialLevel),
		SaveCelestial:      world.MarshalCelestialSheets(s.SaveCelestial),
		PkPoint:            int32(s.PKPoint),
		Guilty:             int32(s.Guilty),
		CurKill:            int32(s.CurKill),
		ExpHold:            s.ExpHold,
		TotKill:            uint32(s.TotKill),
		HasBaseScore:       true, // the world always knows the base it simulates
		BaseStr:            int32(s.BaseStr),
		BaseInt:            int32(s.BaseInt),
		BaseDex:            int32(s.BaseDex),
		BaseCon:            int32(s.BaseCon),
		BaseMaxHp:          s.BaseMaxHP,
		BaseMaxMp:          s.BaseMaxMP,
		Special:            make([]int32, len(s.BaseSpecial)),
		SkillBar:           make([]uint32, len(s.SkillBar)),
		ShortSkill:         make([]uint32, len(s.ShortSkill)),
	}
	for i, v := range s.BaseSpecial {
		c.Special[i] = int32(v)
	}
	for i, v := range s.SkillBar {
		c.SkillBar[i] = uint32(v)
	}
	if q := s.DailyQuest; q != nil {
		c.DailyQuest = &dbv1.DailyQuest{
			Index: int32(q.Index), LastTime: q.LastTime,
			Count1: int32(q.Counts[0]), Count2: int32(q.Counts[1]), Count3: int32(q.Counts[2]),
		}
	}
	for i, v := range s.ShortSkill {
		c.ShortSkill[i] = uint32(v)
	}
	// Persist the Divine buff (only while still active) as one affect row carrying the
	// absolute deadline in Time, so it survives relog (captura §B). The other live
	// buff slots persist as raw rows (Time in 8s affect ticks).
	if s.DivineEnd > time.Now().Unix() {
		c.Affects = append(c.Affects, &dbv1.Affect{Type: int32(world.AffectDivine), Level: 1, Time: uint32(s.DivineEnd)})
	}
	for _, a := range s.Affects {
		if a.Type == 0 || a.Type == world.AffectDivine {
			continue
		}
		c.Affects = append(c.Affects, &dbv1.Affect{
			Type:  int32(a.Type),
			Value: int32(a.Value),
			Level: int32(a.Level),
			Time:  a.Time,
		})
	}
	return c
}

func savedItemsToProto(items []world.SavedItem) []*dbv1.Item {
	if len(items) == 0 {
		return nil
	}
	out := make([]*dbv1.Item, 0, len(items))
	for _, it := range items {
		out = append(out, &dbv1.Item{
			Slot:      int32(it.Slot),
			Index:     int32(it.Index),
			Eff1:      int32(it.Eff1),
			Effv1:     int32(it.EffV1),
			Eff2:      int32(it.Eff2),
			Effv2:     int32(it.EffV2),
			Eff3:      int32(it.Eff3),
			Effv3:     int32(it.EffV3),
			ExpiresAt: it.ExpiresAt,
		})
	}
	return out
}
