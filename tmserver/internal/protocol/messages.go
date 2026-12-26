package protocol

import (
	"encoding/binary"
	"fmt"
)

// This file holds explicit, offset-by-offset codecs for the critical message
// bodies from protocol-spec.md §3.5. Bodies are the bytes AFTER the 12-byte
// header (Frame.Payload), so the offsets below are doc-offset minus HeaderSize.
//
// Network messages are pack(1) (no padding) — unlike the save structs of Phase 2
// (natural alignment). Every field is read/written by explicit offset,
// little-endian (general-rule 4). Variable-length bodies (Attack Dam[13], Trade)
// and the billing _AUTH_GAME (196 B, UNVERIFIED) are deferred — see the bottom
// of this file.

// le is the wire byte order for all CPSock messages (little-endian, x86).
var le = binary.LittleEndian

// MsgAccountLoginBody is the body of MSG_AccountLogin (C→S, Type 0x020D),
// protocol-spec.md §3.5 / Basedef.h:1545-1561, pack(1). Total packet 116 bytes.
//
// AccountPassword is plaintext on the wire — a security debt hashed at import
// (Phase 2/7). ClientVersion must equal AppVersion (7640); that check is handler
// logic (Phase 4), not codec.
type MsgAccountLoginBody struct {
	AccountPassword [12]byte
	AccountName     [16]byte
	Zero            [52]byte
	ClientVersion   int32
	DBNeedSave      int32
	AdapterName     [4]int32
}

// MsgAccountLoginBodySize is the body length; the full packet is HeaderSize+this.
const MsgAccountLoginBodySize = 104

// Decode parses an MSG_AccountLogin body from b (length MsgAccountLoginBodySize).
func (m *MsgAccountLoginBody) Decode(b []byte) error {
	if len(b) < MsgAccountLoginBodySize {
		return fmt.Errorf("protocol: MsgAccountLoginBody.Decode: have %d, need %d", len(b), MsgAccountLoginBodySize)
	}
	copy(m.AccountPassword[:], b[0:12])
	copy(m.AccountName[:], b[12:28])
	copy(m.Zero[:], b[28:80])
	m.ClientVersion = int32(le.Uint32(b[80:84]))
	m.DBNeedSave = int32(le.Uint32(b[84:88]))
	for i := 0; i < 4; i++ {
		m.AdapterName[i] = int32(le.Uint32(b[88+i*4 : 92+i*4]))
	}
	return nil
}

// Encode writes the MSG_AccountLogin body into a new MsgAccountLoginBodySize slice.
func (m *MsgAccountLoginBody) Encode() []byte {
	b := make([]byte, MsgAccountLoginBodySize)
	copy(b[0:12], m.AccountPassword[:])
	copy(b[12:28], m.AccountName[:])
	copy(b[28:80], m.Zero[:])
	le.PutUint32(b[80:84], uint32(m.ClientVersion))
	le.PutUint32(b[84:88], uint32(m.DBNeedSave))
	for i := 0; i < 4; i++ {
		le.PutUint32(b[88+i*4:92+i*4], uint32(m.AdapterName[i]))
	}
	return b
}

// MsgCreateCharacterBody — MSG_CreateCharacter (C→S, 0x020F), Basedef.h:1598-1605.
// Total packet 36 bytes.
type MsgCreateCharacterBody struct {
	Slot     int32
	MobName  [16]byte
	MobClass int32
}

// MsgCreateCharacterBodySize is the body length.
const MsgCreateCharacterBodySize = 24

// Decode parses an MSG_CreateCharacter body from b.
func (m *MsgCreateCharacterBody) Decode(b []byte) error {
	if len(b) < MsgCreateCharacterBodySize {
		return fmt.Errorf("protocol: MsgCreateCharacterBody.Decode: have %d, need %d", len(b), MsgCreateCharacterBodySize)
	}
	m.Slot = int32(le.Uint32(b[0:4]))
	copy(m.MobName[:], b[4:20])
	m.MobClass = int32(le.Uint32(b[20:24]))
	return nil
}

// Encode writes the MSG_CreateCharacter body into a new slice.
func (m *MsgCreateCharacterBody) Encode() []byte {
	b := make([]byte, MsgCreateCharacterBodySize)
	le.PutUint32(b[0:4], uint32(m.Slot))
	copy(b[4:20], m.MobName[:])
	le.PutUint32(b[20:24], uint32(m.MobClass))
	return b
}

// MsgDeleteCharacterBody — MSG_DeleteCharacter (C→S, 0x0211), Basedef.h:1608-1616.
// Total packet 44 bytes. Password confirms the deletion.
type MsgDeleteCharacterBody struct {
	Slot     int32
	MobName  [16]byte
	Password [12]byte
}

// MsgDeleteCharacterBodySize is the body length.
const MsgDeleteCharacterBodySize = 32

// Decode parses an MSG_DeleteCharacter body from b.
func (m *MsgDeleteCharacterBody) Decode(b []byte) error {
	if len(b) < MsgDeleteCharacterBodySize {
		return fmt.Errorf("protocol: MsgDeleteCharacterBody.Decode: have %d, need %d", len(b), MsgDeleteCharacterBodySize)
	}
	m.Slot = int32(le.Uint32(b[0:4]))
	copy(m.MobName[:], b[4:20])
	copy(m.Password[:], b[20:32])
	return nil
}

// Encode writes the MSG_DeleteCharacter body into a new slice.
func (m *MsgDeleteCharacterBody) Encode() []byte {
	b := make([]byte, MsgDeleteCharacterBodySize)
	le.PutUint32(b[0:4], uint32(m.Slot))
	copy(b[4:20], m.MobName[:])
	copy(b[20:32], m.Password[:])
	return b
}

// MsgCharacterLoginBody — MSG_CharacterLogin (C→S, 0x0213), Basedef.h:1674-1680.
// Total packet 20 bytes.
type MsgCharacterLoginBody struct {
	Slot  int32
	Force int32
}

// MsgCharacterLoginBodySize is the body length.
const MsgCharacterLoginBodySize = 8

// Decode parses an MSG_CharacterLogin body from b.
func (m *MsgCharacterLoginBody) Decode(b []byte) error {
	if len(b) < MsgCharacterLoginBodySize {
		return fmt.Errorf("protocol: MsgCharacterLoginBody.Decode: have %d, need %d", len(b), MsgCharacterLoginBodySize)
	}
	m.Slot = int32(le.Uint32(b[0:4]))
	m.Force = int32(le.Uint32(b[4:8]))
	return nil
}

// Encode writes the MSG_CharacterLogin body into a new slice.
func (m *MsgCharacterLoginBody) Encode() []byte {
	b := make([]byte, MsgCharacterLoginBodySize)
	le.PutUint32(b[0:4], uint32(m.Slot))
	le.PutUint32(b[4:8], uint32(m.Force))
	return b
}

// MsgActionBody — MSG_Action (movement, C↔S, 0x036C/0x0366/0x0368),
// Basedef.h:2070-2082. Total packet 52 bytes. Effect: 0=walking, 1=teleporting.
type MsgActionBody struct {
	PosX    int16
	PosY    int16
	Effect  int32
	Speed   int32
	Route   [24]byte
	TargetX int16
	TargetY int16
}

// MsgActionBodySize is the body length.
const MsgActionBodySize = 40

// Decode parses an MSG_Action body from b.
func (m *MsgActionBody) Decode(b []byte) error {
	if len(b) < MsgActionBodySize {
		return fmt.Errorf("protocol: MsgActionBody.Decode: have %d, need %d", len(b), MsgActionBodySize)
	}
	m.PosX = int16(le.Uint16(b[0:2]))
	m.PosY = int16(le.Uint16(b[2:4]))
	m.Effect = int32(le.Uint32(b[4:8]))
	m.Speed = int32(le.Uint32(b[8:12]))
	copy(m.Route[:], b[12:36])
	m.TargetX = int16(le.Uint16(b[36:38]))
	m.TargetY = int16(le.Uint16(b[38:40]))
	return nil
}

// Encode writes the MSG_Action body into a new slice.
func (m *MsgActionBody) Encode() []byte {
	b := make([]byte, MsgActionBodySize)
	le.PutUint16(b[0:2], uint16(m.PosX))
	le.PutUint16(b[2:4], uint16(m.PosY))
	le.PutUint32(b[4:8], uint32(m.Effect))
	le.PutUint32(b[8:12], uint32(m.Speed))
	copy(b[12:36], m.Route[:])
	le.PutUint16(b[36:38], uint16(m.TargetX))
	le.PutUint16(b[38:40], uint16(m.TargetY))
	return b
}

// MsgDropItemBody — MSG_DropItem (C→S, 0x0272), handlers/_MSG_DropItem.md.
// Layout per Basedef.h:2003 and the client's TMFieldScene DropItem; the client's
// trailing u16 ItemID is unused. MSG_CNFDropItem (S→C, Basedef.h:2236) is these
// 16 bytes exactly.
type MsgDropItemBody struct {
	SourType int32
	SourPos  int32
	Rotate   int32
	GridX    uint16
	GridY    uint16
}

// MsgDropItemBodySize is the body length.
const MsgDropItemBodySize = 16

// Decode parses an MSG_DropItem body.
func (m *MsgDropItemBody) Decode(b []byte) error {
	if len(b) < MsgDropItemBodySize {
		return fmt.Errorf("protocol: MsgDropItemBody.Decode: have %d, need %d", len(b), MsgDropItemBodySize)
	}
	m.SourType = int32(le.Uint32(b[0:4]))
	m.SourPos = int32(le.Uint32(b[4:8]))
	m.Rotate = int32(le.Uint32(b[8:12]))
	m.GridX = le.Uint16(b[12:14])
	m.GridY = le.Uint16(b[14:16])
	return nil
}

// Encode writes the MSG_DropItem body into a new slice.
func (m *MsgDropItemBody) Encode() []byte {
	b := make([]byte, MsgDropItemBodySize)
	le.PutUint32(b[0:4], uint32(m.SourType))
	le.PutUint32(b[4:8], uint32(m.SourPos))
	le.PutUint32(b[8:12], uint32(m.Rotate))
	le.PutUint16(b[12:14], m.GridX)
	le.PutUint16(b[14:16], m.GridY)
	return b
}

// MsgGetItemBody — MSG_GetItem (C→S, 0x0270), handlers/_MSG_GetItem.md. ItemID is
// the ground id + GroundItemIDOffset (10000).
//
// Layout: int DestType, int DestPos, u16 ItemID, u16 GridX, u16 GridY
// (Basedef.h:1482; the client fills it in TMHuman.cpp GetItem). ItemID is
// widened to int32 for the handler's arithmetic.
// Legacy: MSG_GetItem (Basedef.h:1983-1991).
type MsgGetItemBody struct {
	DestType int32
	DestPos  int32
	ItemID   int32
	GridX    uint16
	GridY    uint16
}

// MsgGetItemBodySize is the body length.
const MsgGetItemBodySize = 14

// Decode parses an MSG_GetItem body.
func (m *MsgGetItemBody) Decode(b []byte) error {
	if len(b) < MsgGetItemBodySize {
		return fmt.Errorf("protocol: MsgGetItemBody.Decode: have %d, need %d", len(b), MsgGetItemBodySize)
	}
	m.DestType = int32(le.Uint32(b[0:4]))
	m.DestPos = int32(le.Uint32(b[4:8]))
	m.ItemID = int32(le.Uint16(b[8:10]))
	m.GridX = le.Uint16(b[10:12])
	m.GridY = le.Uint16(b[12:14])
	return nil
}

// Encode writes the MSG_GetItem body into a new slice.
func (m *MsgGetItemBody) Encode() []byte {
	b := make([]byte, MsgGetItemBodySize)
	le.PutUint32(b[0:4], uint32(m.DestType))
	le.PutUint32(b[4:8], uint32(m.DestPos))
	le.PutUint16(b[8:10], uint16(m.ItemID))
	le.PutUint16(b[10:12], m.GridX)
	le.PutUint16(b[12:14], m.GridY)
	return b
}

// EncodeCNFGetItemBody writes MSG_CNFGetItem (Basedef.h: int DestType, int
// DestPos, STRUCT_ITEM Item). The legacy leaves Item zeroed and follows with a
// SendItem (_MSG_GetItem.cpp:235-252).
// Legacy: MSG_CNFGetItem (Basedef.h:1994-2000).
func EncodeCNFGetItemBody(destType, destPos int32) []byte {
	b := make([]byte, 16)
	le.PutUint32(b[0:4], uint32(destType))
	le.PutUint32(b[4:8], uint32(destPos))
	return b
}

// MsgUseItemBody — MSG_UseItem (C↔S, 0x0373), protocol-spec.md §3.5
// (Basedef.h:2196-2206). Documented layout.
type MsgUseItemBody struct {
	SourType int32
	SourPos  int32
	DestType int32
	DestPos  int32
	GridX    uint16
	GridY    uint16
	WarpID   uint16
}

// MsgUseItemBodySize is the body length (doc total 34 − HeaderSize 12).
const MsgUseItemBodySize = 22

// Decode parses an MSG_UseItem body.
func (m *MsgUseItemBody) Decode(b []byte) error {
	if len(b) < MsgUseItemBodySize {
		return fmt.Errorf("protocol: MsgUseItemBody.Decode: have %d, need %d", len(b), MsgUseItemBodySize)
	}
	m.SourType = int32(le.Uint32(b[0:4]))
	m.SourPos = int32(le.Uint32(b[4:8]))
	m.DestType = int32(le.Uint32(b[8:12]))
	m.DestPos = int32(le.Uint32(b[12:16]))
	m.GridX = le.Uint16(b[16:18])
	m.GridY = le.Uint16(b[18:20])
	m.WarpID = le.Uint16(b[20:22])
	return nil
}

// Encode writes the MSG_UseItem body into a new slice.
func (m *MsgUseItemBody) Encode() []byte {
	b := make([]byte, MsgUseItemBodySize)
	le.PutUint32(b[0:4], uint32(m.SourType))
	le.PutUint32(b[4:8], uint32(m.SourPos))
	le.PutUint32(b[8:12], uint32(m.DestType))
	le.PutUint32(b[12:16], uint32(m.DestPos))
	le.PutUint16(b[16:18], m.GridX)
	le.PutUint16(b[18:20], m.GridY)
	le.PutUint16(b[20:22], m.WarpID)
	return b
}

// WireEffect is one effect/value pair of a wire STRUCT_ITEM.
type WireEffect struct {
	Effect uint8
	Value  uint8
}

// WireItem is a STRUCT_ITEM as it appears in messages (8 bytes): sIndex + 3
// effect pairs (Basedef.h:500-522). Index==0 is an empty slot.
type WireItem struct {
	Index   int16
	Effects [3]WireEffect
}

func decodeWireItem(b []byte) WireItem {
	var it WireItem
	it.Index = int16(le.Uint16(b[0:2]))
	for i := 0; i < 3; i++ {
		it.Effects[i] = WireEffect{Effect: b[2+i*2], Value: b[3+i*2]}
	}
	return it
}

func encodeWireItem(b []byte, it WireItem) {
	le.PutUint16(b[0:2], uint16(it.Index))
	for i := 0; i < 3; i++ {
		b[2+i*2] = it.Effects[i].Effect
		b[3+i*2] = it.Effects[i].Value
	}
}

// MaxTrade is MAX_TRADE (Basedef.h:139): max items offered in one trade.
const MaxTrade = 15

// MsgTradingItemBody — MSG_TradingItem (C→S, 0x0376), protocol-spec.md §3.5
// (Basedef.h:2103-2113): move an item into/out of the trade window. WarpID is the
// opponent's id.
type MsgTradingItemBody struct {
	DestPlace uint8
	DestSlot  uint8
	SrcPlace  uint8
	SrcSlot   uint8
	WarpID    int32
}

// MsgTradingItemBodySize is the body length.
const MsgTradingItemBodySize = 8

// Decode parses an MSG_TradingItem body.
func (m *MsgTradingItemBody) Decode(b []byte) error {
	if len(b) < MsgTradingItemBodySize {
		return fmt.Errorf("protocol: MsgTradingItemBody.Decode: have %d, need %d", len(b), MsgTradingItemBodySize)
	}
	m.DestPlace, m.DestSlot, m.SrcPlace, m.SrcSlot = b[0], b[1], b[2], b[3]
	m.WarpID = int32(le.Uint32(b[4:8]))
	return nil
}

// Encode writes the MSG_TradingItem body into a new slice.
func (m *MsgTradingItemBody) Encode() []byte {
	b := make([]byte, MsgTradingItemBodySize)
	b[0], b[1], b[2], b[3] = m.DestPlace, m.DestSlot, m.SrcPlace, m.SrcSlot
	le.PutUint32(b[4:8], uint32(m.WarpID))
	return b
}

// MsgTradeBody — MSG_Trade (C↔S, 0x0383), protocol-spec.md §3.5
// (Basedef.h:2435-2445): the trade confirmation, carrying the full offer. An
// offer entry i is active when Item[i].Index != 0; InvenPos[i] is its carry slot.
type MsgTradeBody struct {
	Item       [MaxTrade]WireItem
	InvenPos   [MaxTrade]uint8
	TradeMoney int32
	MyCheck    uint8
	OpponentID uint16
}

// MsgTradeBodySize is the body length. MSG_Trade sits outside any pack(1)
// block (the next one opens at Basedef.h:2451), so MSVC aligns it: InvenPos
// @120, 1 pad, TradeMoney @136, MyCheck @140, 1 pad, OpponentID @142 = 144
// (the 7662 client sends 144, seen live 29/11). The packed 142 layout put
// OpponentID on garbage and every trade was dropped.
const (
	MsgTradeBodySize = 144
	tradeMoneyOff    = 136
	tradeCheckOff    = 140
	tradeOpponentOff = 142
)

// ItemSize is the wire STRUCT_ITEM size (8 bytes).
const ItemSize = 8

// Decode parses an MSG_Trade body.
func (m *MsgTradeBody) Decode(b []byte) error {
	if len(b) < MsgTradeBodySize {
		return fmt.Errorf("protocol: MsgTradeBody.Decode: have %d, need %d", len(b), MsgTradeBodySize)
	}
	for i := 0; i < MaxTrade; i++ {
		m.Item[i] = decodeWireItem(b[i*ItemSize:])
	}
	off := MaxTrade * ItemSize
	copy(m.InvenPos[:], b[off:off+MaxTrade])
	m.TradeMoney = int32(le.Uint32(b[tradeMoneyOff:]))
	m.MyCheck = b[tradeCheckOff]
	m.OpponentID = le.Uint16(b[tradeOpponentOff:])
	return nil
}

// Encode writes the MSG_Trade body into a new slice.
func (m *MsgTradeBody) Encode() []byte {
	b := make([]byte, MsgTradeBodySize)
	for i := 0; i < MaxTrade; i++ {
		encodeWireItem(b[i*ItemSize:], m.Item[i])
	}
	off := MaxTrade * ItemSize
	copy(b[off:off+MaxTrade], m.InvenPos[:])
	le.PutUint32(b[tradeMoneyOff:], uint32(m.TradeMoney))
	b[tradeCheckOff] = m.MyCheck
	le.PutUint16(b[tradeOpponentOff:], m.OpponentID)
	return b
}

// Bonus types and details for MSG_ApplyBonus (protocol-spec.md §3.5).
const (
	BonusScore   = 0 // distribute a stat point
	BonusSpecial = 1
	BonusSkill   = 2

	DetailStr = 0
	DetailInt = 1
	DetailDex = 2
	DetailCon = 3
)

// MsgApplyBonusBody — MSG_ApplyBonus (C→S, 0x0277), protocol-spec.md §3.5
// (Basedef.h:2144-2151): distribute a free attribute point.
type MsgApplyBonusBody struct {
	BonusType int16
	Detail    int16
	TargetID  uint16
}

// MsgApplyBonusBodySize is the body length.
const MsgApplyBonusBodySize = 6

// Decode parses an MSG_ApplyBonus body.
func (m *MsgApplyBonusBody) Decode(b []byte) error {
	if len(b) < MsgApplyBonusBodySize {
		return fmt.Errorf("protocol: MsgApplyBonusBody.Decode: have %d, need %d", len(b), MsgApplyBonusBodySize)
	}
	m.BonusType = int16(le.Uint16(b[0:2]))
	m.Detail = int16(le.Uint16(b[2:4]))
	m.TargetID = le.Uint16(b[4:6])
	return nil
}

// Encode writes the MSG_ApplyBonus body into a new slice.
func (m *MsgApplyBonusBody) Encode() []byte {
	b := make([]byte, MsgApplyBonusBodySize)
	le.PutUint16(b[0:2], uint16(m.BonusType))
	le.PutUint16(b[2:4], uint16(m.Detail))
	le.PutUint16(b[4:6], m.TargetID)
	return b
}

// MsgWhisperBody — MSG_MessageWhisper (C→S, 0x0334): MobName is the destination
// player (or a command keyword); String is the message text (NUL-terminated, the
// remainder of the body).
// Legacy: MSG_MessageWhisper (Basedef.h:1797-1802).
type MsgWhisperBody struct {
	MobName [16]byte
	String  []byte
}

// Decode parses an MSG_MessageWhisper body (MobName + trailing string).
func (m *MsgWhisperBody) Decode(b []byte) error {
	if len(b) < 16 {
		return fmt.Errorf("protocol: MsgWhisperBody.Decode: have %d, need >= 16", len(b))
	}
	copy(m.MobName[:], b[0:16])
	m.String = append([]byte(nil), b[16:]...)
	return nil
}

// Encode writes the MSG_MessageWhisper body into a new slice.
func (m *MsgWhisperBody) Encode() []byte {
	b := make([]byte, 16+len(m.String))
	copy(b[0:16], m.MobName[:])
	copy(b[16:], m.String)
	return b
}

// MagicTrumpetBodySize is MSG_MagicTrumpet minus the header (Basedef.h:1739-1745):
// char String[MESSAGE_LENGTH] followed by int Color — 100 bytes, so the frame on
// the wire is 112.
const MagicTrumpetBodySize = MessageLength + 4

// magicTrumpetMarker is the offset of the byte the legacy stamps to 1 right after
// copying the text (_MSG_MessageWhisper.cpp:154, "sm_mt.String[94] = 1").
const magicTrumpetMarker = 94

// EncodeMagicTrumpetBody returns the MSG_MagicTrumpet body carrying text (already
// formatted as "[Nome]> mensagem" by the caller).
//
// Parity notes: text is truncated to magicTrumpetMarker-1 bytes so the C string
// always terminates before the marker byte — the legacy strncpy(String, temp, 96)
// could ship an unterminated string and then overwrite byte 94 mid-text. Color
// stays 0: the legacy only memset the first sizeof(MSG_STANDARDPARM) bytes of the
// struct, so it shipped uninitialized stack garbage there, and the patched client
// picks the colour itself (ClientPatch_v7662/Functions.cpp:51).
func EncodeMagicTrumpetBody(text string) []byte {
	b := make([]byte, MagicTrumpetBodySize)
	copy(b[:magicTrumpetMarker-1], text)
	b[magicTrumpetMarker] = 1
	return b
}

// MsgSendReqPartyBody is MSG_SendReqParty (C↔S, 0x037F): PartyID is the leader
// and Unk carries the invited player on the client request. This struct is
// outside the legacy pack(1) blocks, so the int field keeps the MSVC x86 padding
// after MobName (Basedef.h:2261-2279).
type MsgSendReqPartyBody struct {
	Class    uint8
	PartyPos uint8
	Level    uint16
	MaxHP    uint16
	HP       uint16
	PartyID  int16
	MobName  [16]byte
	Unk      int32
	Target   int16
}

// MsgSendReqPartyBodySize is the body length of this source's struct (with
// the trailing Target). The 7662 client sends and expects only 32 bytes (44
// with the header, seen live 29/11): the struct without Target.
const (
	MsgSendReqPartyBodySize       = 36
	MsgSendReqPartyClientBodySize = 32
)

// Decode parses an MSG_SendReqParty body; Target is read only when present.
func (m *MsgSendReqPartyBody) Decode(b []byte) error {
	if len(b) < MsgSendReqPartyClientBodySize {
		return fmt.Errorf("protocol: MsgSendReqPartyBody.Decode: have %d, need %d", len(b), MsgSendReqPartyClientBodySize)
	}
	if len(b) < MsgSendReqPartyBodySize {
		b = append(b[:len(b):len(b)], make([]byte, MsgSendReqPartyBodySize-len(b))...)
	}
	m.Class = b[0]
	m.PartyPos = b[1]
	m.Level = le.Uint16(b[2:4])
	m.MaxHP = le.Uint16(b[4:6])
	m.HP = le.Uint16(b[6:8])
	m.PartyID = int16(le.Uint16(b[8:10]))
	copy(m.MobName[:], b[10:26])
	m.Unk = int32(le.Uint32(b[28:32]))
	m.Target = int16(le.Uint16(b[32:34]))
	return nil
}

// Encode writes the MSG_SendReqParty body into a new slice.
func (m *MsgSendReqPartyBody) Encode() []byte {
	b := make([]byte, MsgSendReqPartyClientBodySize) // the 7662 client struct has no Target
	b[0] = m.Class
	b[1] = m.PartyPos
	le.PutUint16(b[2:4], m.Level)
	le.PutUint16(b[4:6], m.MaxHP)
	le.PutUint16(b[6:8], m.HP)
	le.PutUint16(b[8:10], uint16(m.PartyID))
	copy(b[10:26], m.MobName[:])
	le.PutUint32(b[28:32], uint32(m.Unk))
	return b
}

// MsgAcceptPartyBody is MSG_AcceptParty (C↔S, 0x03AB): LeaderID is who invited
// me. The natural-alignment tail padding keeps sizeof(MSG_AcceptParty)==32.
// Legacy: MSG_AcceptParty (Basedef.h:2548-2554).
type MsgAcceptPartyBody struct {
	LeaderID int16
	MobName  [16]byte
}

// MsgAcceptPartyBodySize is the body length.
const MsgAcceptPartyBodySize = 20

// Decode parses an MSG_AcceptParty body.
func (m *MsgAcceptPartyBody) Decode(b []byte) error {
	if len(b) < MsgAcceptPartyBodySize {
		return fmt.Errorf("protocol: MsgAcceptPartyBody.Decode: have %d, need %d", len(b), MsgAcceptPartyBodySize)
	}
	m.LeaderID = int16(le.Uint16(b[0:2]))
	copy(m.MobName[:], b[2:18])
	return nil
}

// Encode writes the MSG_AcceptParty body into a new slice.
func (m *MsgAcceptPartyBody) Encode() []byte {
	b := make([]byte, MsgAcceptPartyBodySize)
	le.PutUint16(b[0:2], uint16(m.LeaderID))
	copy(b[2:18], m.MobName[:])
	return b
}

// MsgRemovePartyBody is MSG_RemoveParty (S→C, 0x037E), sent by legacy
// SendRemoveParty. LeaderConn is 0 when clearing the recipient's whole party UI,
// or the conn that left/was kicked when notifying remaining members.
type MsgRemovePartyBody struct {
	LeaderConn int16
	Unk        int16
}

// MsgRemovePartyBodySize is sizeof(MSG_RemoveParty) minus the common header.
const MsgRemovePartyBodySize = 4

// Encode writes the MSG_RemoveParty body into a new slice.
func (m *MsgRemovePartyBody) Encode() []byte {
	b := make([]byte, MsgRemovePartyBodySize)
	le.PutUint16(b[0:2], uint16(m.LeaderConn))
	le.PutUint16(b[2:4], uint16(m.Unk))
	return b
}

// MsgCNFAddPartyBody is MSG_CNFAddParty (S→C, 0x037D), emitted by SendAddParty
// to synchronize one party UI slot. For PartyPos 0 the legacy writes LeaderConn
// as the displayed entity id; for non-zero slots it writes 30000 and carries the
// entity id in PartyID.
type MsgCNFAddPartyBody struct {
	LeaderConn uint16
	Level      uint16
	MaxHP      uint16
	HP         uint16
	PartyID    uint16
	MobName    [16]byte
	Target     uint16
}

// MsgCNFAddPartyBodySize is the body length after the common 12-byte header.
const MsgCNFAddPartyBodySize = 28

// Encode writes the MSG_CNFAddParty body into a new slice.
func (m *MsgCNFAddPartyBody) Encode() []byte {
	b := make([]byte, MsgCNFAddPartyBodySize)
	le.PutUint16(b[0:2], m.LeaderConn)
	le.PutUint16(b[2:4], m.Level)
	le.PutUint16(b[4:6], m.MaxHP)
	le.PutUint16(b[6:8], m.HP)
	le.PutUint16(b[8:10], m.PartyID)
	copy(b[10:26], m.MobName[:])
	le.PutUint16(b[26:28], m.Target)
	return b
}

// StandardParm reads the single leading int32 field (Parm) of a MSG_STANDARDPARM
// body (used by Deposit/Withdraw: Parm = the gold amount).
func StandardParm(b []byte) (parm int32, ok bool) {
	if len(b) < 4 {
		return 0, false
	}
	return int32(le.Uint32(b[0:4])), true
}

// StandardParm2 reads the two leading int32 fields (Parm1, Parm2) of a
// MSG_STANDARDPARM2 body (used by InviteGuild, War, ChallangeConfirm).
func StandardParm2(b []byte) (parm1, parm2 int32, ok bool) {
	if len(b) < 8 {
		return 0, 0, false
	}
	return int32(le.Uint32(b[0:4])), int32(le.Uint32(b[4:8])), true
}

// EncodeStandardParm builds a MSG_STANDARDPARM body (single int32 Parm), e.g.
// MSG_PKInfo (SendPKInfo, SendFunc.cpp:1869).
func EncodeStandardParm(parm int32) []byte {
	b := make([]byte, 4)
	le.PutUint32(b, uint32(parm))
	return b
}

// DailyQuestData is the STRUCT_QUESTDIARIA body.
type DailyQuestData struct {
	Index      int16
	Count, Max [3]int16
	Items      int16
	Exp, Gold  int32
}

// EncodeDailyQuest builds the 24-byte daily quest body: eight shorts, two longs.
func EncodeDailyQuest(q DailyQuestData) []byte {
	b := make([]byte, 24)
	for i, v := range []int16{q.Index, q.Count[0], q.Count[1], q.Count[2], q.Max[0], q.Max[1], q.Max[2], q.Items} {
		le.PutUint16(b[i*2:], uint16(v))
	}
	le.PutUint32(b[16:], uint32(q.Exp))
	le.PutUint32(b[20:], uint32(q.Gold))
	return b
}

// EncodeMobCounter builds the p3BB body (Value, Total).
// Legacy: SendCounterMob (SendFunc.cpp:1961-1974).
func EncodeMobCounter(value, total int16) []byte {
	b := make([]byte, 4)
	le.PutUint16(b, uint16(value))
	le.PutUint16(b[2:], uint16(total))
	return b
}

// EncodeSetShortSkill builds the MSG_SetShortSkill body (Basedef.h:2115):
// Skill1[4] (MOB.SkillBar) then Skill2[16] (CUser.CharShortSkill), the same
// 20 bytes the client sends when it edits its hotbar.
// Legacy: MSG_SetShortSkill (Basedef.h:2116-2121).
func EncodeSetShortSkill(skill1 [4]uint8, skill2 [16]uint8) []byte {
	b := make([]byte, 0, len(skill1)+len(skill2))
	b = append(b, skill1[:]...)
	return append(b, skill2[:]...)
}

// EncodeStandardParm2 builds a MSG_STANDARDPARM2 body.
// Legacy: SendClientSignalParm2; MSG_STANDARDPARM2 (SendFunc.cpp:328-339; Basedef.h:1260-1265).
func EncodeStandardParm2(parm1, parm2 int32) []byte {
	b := make([]byte, 8)
	le.PutUint32(b[0:4], uint32(parm1))
	le.PutUint32(b[4:8], uint32(parm2))
	return b
}

// EncodeEnvEffect builds a MSG_EnvEffect body (x1,y1,x2,y2,Effect,EffectParm —
// six int16 fields, Basedef.h:2529), used for the duel arena's closing-wall
// visual (SendEnvEffect, SendFunc.cpp:456).
func EncodeEnvEffect(x1, y1, x2, y2, effect, effectParm int16) []byte {
	b := make([]byte, 12)
	le.PutUint16(b[0:2], uint16(x1))
	le.PutUint16(b[2:4], uint16(y1))
	le.PutUint16(b[4:6], uint16(x2))
	le.PutUint16(b[6:8], uint16(y2))
	le.PutUint16(b[8:10], uint16(effect))
	le.PutUint16(b[10:12], uint16(effectParm))
	return b
}

// MsgUpdateWeatherBodySize is the MSG_UpdateWeather payload: a single int32
// CurrentWeather (Basedef.h:2167-2173), so 16 bytes on the wire with the header.
const MsgUpdateWeatherBodySize = 4

// EncodeUpdateWeather builds a MSG_UpdateWeather body. The legacy broadcasts it
// to every USER_PLAY connection with HEADER.ID = ESCENE_FIELD, not per grid
// (SendWeather, SendFunc.cpp:1669-1696).
//
// Note the width mismatch is legacy, not a bug here: this packet carries an
// int32, while the same value rides MSG_CNFCharacterLogin as an unsigned short
// (Basedef.h:1682-1695). Only 0/1/2 are ever sent, so both are equivalent.
func EncodeUpdateWeather(weather int32) []byte {
	b := make([]byte, MsgUpdateWeatherBodySize)
	le.PutUint32(b, uint32(weather))
	return b
}

// EncodeStandardParm3 builds a three-int32 signal body, used by SendWarInfo
// (Guild, castle clan, ally/war target).
// Legacy: SendClientSignalParm3; MSG_STANDARDPARM3 (SendFunc.cpp:341-353; Basedef.h:1274-1280).
func EncodeStandardParm3(parm1, parm2, parm3 int32) []byte {
	b := make([]byte, 12)
	le.PutUint32(b[0:4], uint32(parm1))
	le.PutUint32(b[4:8], uint32(parm2))
	le.PutUint32(b[8:12], uint32(parm3))
	return b
}

// MaxCombine is the number of input slots in a combine packet: MAX_COMBINE
// (Basedef.h:173). The base Anct recipe only uses Item[0]/Item[1], but the
// Odin family's "+12+" recipe (GetMatchCombineOdin, GetFunc.cpp:551) reads up
// to Item[6] — 7 of the 8 slots — so the full size is required for parity.
const MaxCombine = 8

// MsgCombineItemBody — MSG_CombineItem (C→S, 0x03A6 and the Item[]-based
// variants), game-rules.md §3.1. An input i is active when Item[i].Index != 0;
// InvenPos[i] is its carry slot.
//
// The layout is the C struct verbatim (Basedef.h:2344-2351):
//
//	struct MSG_CombineItem { _MSG; STRUCT_ITEM Item[MAX_COMBINE]; char InvenPos[MAX_COMBINE]; };
//
// so the body is 8*8 + 8 = 72 bytes and the frame 84.
type MsgCombineItemBody struct {
	Item     [MaxCombine]WireItem
	InvenPos [MaxCombine]uint8
}

// MsgCombineItemBodySize is the body length.
const MsgCombineItemBodySize = MaxCombine*ItemSize + MaxCombine

// Decode parses an MSG_CombineItem body.
func (m *MsgCombineItemBody) Decode(b []byte) error {
	if len(b) < MsgCombineItemBodySize {
		return fmt.Errorf("protocol: MsgCombineItemBody.Decode: have %d, need %d", len(b), MsgCombineItemBodySize)
	}
	for i := 0; i < MaxCombine; i++ {
		m.Item[i] = decodeWireItem(b[i*ItemSize:])
	}
	copy(m.InvenPos[:], b[MaxCombine*ItemSize:MaxCombine*ItemSize+MaxCombine])
	return nil
}

// Encode writes the MSG_CombineItem body into a new slice.
func (m *MsgCombineItemBody) Encode() []byte {
	b := make([]byte, MsgCombineItemBodySize)
	for i := 0; i < MaxCombine; i++ {
		encodeWireItem(b[i*ItemSize:], m.Item[i])
	}
	copy(b[MaxCombine*ItemSize:], m.InvenPos[:])
	return b
}

// MaxTarget is MAX_TARGET (Basedef.h:233): the max number of targets per attack.
const MaxTarget = 13

// Attack Dam[] layout within the body: each STRUCT_DAM is {int32 TargetID; int32
// Damage} at MsgAttackDamOffset + i*MsgAttackDamStride (protocol-spec.md §3.5).
const (
	MsgAttackDamOffset = 48 // doc offset 60 − HeaderSize 12
	MsgAttackDamStride = 8
)

// DamEntry is one STRUCT_DAM (target + resolved damage). Damage is
// server-authoritative; negative values are miss/block codes.
// Legacy: STRUCT_DAM (Basedef.h:2392-2397).
type DamEntry struct {
	TargetID int32
	Damage   int32
}

// MsgAttackBody decodes the fields of MSG_Attack / MSG_AttackOne / MSG_AttackTwo
// the server needs (protocol-spec.md §3.5, Basedef.h:2400-2432). The number of
// Dam entries is derived from the body length (the variants differ only in how
// many targets they carry).
// Legacy: MSG_AttackOne and MSG_AttackTwo (Basedef.h:2452-2484, 2488-2521).
type MsgAttackBody struct {
	CurrentHp      int32
	CurrentExp     int64
	PosX           uint16
	PosY           uint16
	TargetX        uint16
	TargetY        uint16
	AttackerID     uint16
	Progress       uint16
	Motion         uint8
	DoubleCritical uint8
	CurrentMp      int32
	SkillIndex     int16
	ReqMp          int16
	Dam            []DamEntry
}

// Decode parses an attack body. b must be at least MsgAttackDamOffset bytes.
func (m *MsgAttackBody) Decode(b []byte) error {
	if len(b) < MsgAttackDamOffset {
		return fmt.Errorf("protocol: MsgAttackBody.Decode: have %d, need >= %d", len(b), MsgAttackDamOffset)
	}
	m.CurrentHp = int32(le.Uint32(b[4:8]))
	m.CurrentExp = int64(le.Uint64(b[12:20]))
	m.PosX = le.Uint16(b[22:24])
	m.PosY = le.Uint16(b[24:26])
	m.TargetX = le.Uint16(b[26:28])
	m.TargetY = le.Uint16(b[28:30])
	m.AttackerID = le.Uint16(b[30:32])
	m.Progress = le.Uint16(b[32:34])
	m.Motion = b[34]
	m.DoubleCritical = b[36]
	m.CurrentMp = int32(le.Uint32(b[40:44]))
	m.SkillIndex = int16(le.Uint16(b[44:46]))
	m.ReqMp = int16(le.Uint16(b[46:48]))

	n := (len(b) - MsgAttackDamOffset) / MsgAttackDamStride
	if n > MaxTarget {
		n = MaxTarget
	}
	m.Dam = make([]DamEntry, n)
	for i := 0; i < n; i++ {
		off := MsgAttackDamOffset + i*MsgAttackDamStride
		m.Dam[i] = DamEntry{
			TargetID: int32(le.Uint32(b[off : off+4])),
			Damage:   int32(le.Uint32(b[off+4 : off+8])),
		}
	}
	return nil
}

// Encode serializes an attack body (fixed fields + Dam entries). Reserved/unknown
// bytes are zero.
func (m *MsgAttackBody) Encode() []byte {
	b := make([]byte, MsgAttackDamOffset+len(m.Dam)*MsgAttackDamStride)
	le.PutUint32(b[4:8], uint32(m.CurrentHp))
	le.PutUint64(b[12:20], uint64(m.CurrentExp))
	le.PutUint16(b[22:24], m.PosX)
	le.PutUint16(b[24:26], m.PosY)
	le.PutUint16(b[26:28], m.TargetX)
	le.PutUint16(b[28:30], m.TargetY)
	le.PutUint16(b[30:32], m.AttackerID)
	le.PutUint16(b[32:34], m.Progress)
	b[34] = m.Motion
	b[36] = m.DoubleCritical
	le.PutUint32(b[40:44], uint32(m.CurrentMp))
	le.PutUint16(b[44:46], uint16(m.SkillIndex))
	le.PutUint16(b[46:48], uint16(m.ReqMp))
	for i, d := range m.Dam {
		off := MsgAttackDamOffset + i*MsgAttackDamStride
		le.PutUint32(b[off:off+4], uint32(d.TargetID))
		le.PutUint32(b[off+4:off+8], uint32(d.Damage))
	}
	return b
}

// AuthGameSize is sizeof(_AUTH_GAME), the fixed 196-byte TMSrv↔BISrv billing
// packet (CPSock.h:132, protocol-spec.md §1.6).
//
// UNVERIFIED: the internal field layout of _AUTH_GAME is unconfirmed — the live
// struct is char Unk[196] and the "FROM TANTRA" reference layout has not been
// matched to this server (protocol-spec.md §4.3, README pendência). It must be
// captured from real TMSrv↔BISrv traffic before being decoded; implemented in
// Phase 6. See the skipped test in messages_test.go.
const AuthGameSize = 196

// MsgDeleteItemBody — MSG_DeleteItem (C→S, 0x02E4), Basedef.h:2371-2378: destroy a
// carry item. Slot is the carry index; SIndex is the item template id (client sends
// it for validation, but the legacy handler clears the slot unconditionally).
type MsgDeleteItemBody struct {
	Slot   int32
	SIndex int32
}

// MsgDeleteItemBodySize is the body length.
const MsgDeleteItemBodySize = 8

// Decode parses an MSG_DeleteItem body.
func (m *MsgDeleteItemBody) Decode(b []byte) error {
	if len(b) < MsgDeleteItemBodySize {
		return fmt.Errorf("protocol: MsgDeleteItemBody.Decode: have %d, need %d", len(b), MsgDeleteItemBodySize)
	}
	m.Slot = int32(le.Uint32(b[0:4]))
	m.SIndex = int32(le.Uint32(b[4:8]))
	return nil
}

// Encode writes the MSG_DeleteItem body into a new slice.
func (m *MsgDeleteItemBody) Encode() []byte {
	b := make([]byte, MsgDeleteItemBodySize)
	le.PutUint32(b[0:4], uint32(m.Slot))
	le.PutUint32(b[4:8], uint32(m.SIndex))
	return b
}

// MsgSplitItemBody — MSG_SplitItem (C→S, 0x02E5), Basedef.h:2381-2390: peel Num
// units off the stack in carry Slot into a new stack. SIndex is the item template
// id (validated against a splittable whitelist in the handler).
type MsgSplitItemBody struct {
	Slot   int32
	SIndex int32
	Num    int32
}

// MsgSplitItemBodySize is the body length.
const MsgSplitItemBodySize = 12

// Decode parses an MSG_SplitItem body.
func (m *MsgSplitItemBody) Decode(b []byte) error {
	if len(b) < MsgSplitItemBodySize {
		return fmt.Errorf("protocol: MsgSplitItemBody.Decode: have %d, need %d", len(b), MsgSplitItemBodySize)
	}
	m.Slot = int32(le.Uint32(b[0:4]))
	m.SIndex = int32(le.Uint32(b[4:8]))
	m.Num = int32(le.Uint32(b[8:12]))
	return nil
}

// Encode writes the MSG_SplitItem body into a new slice.
func (m *MsgSplitItemBody) Encode() []byte {
	b := make([]byte, MsgSplitItemBodySize)
	le.PutUint32(b[0:4], uint32(m.Slot))
	le.PutUint32(b[4:8], uint32(m.SIndex))
	le.PutUint32(b[8:12], uint32(m.Num))
	return b
}

// MsgUpdateItemBody — MSG_UpdateItem (C↔S, 0x0374), Basedef.h:2214-2221: gate/door
// interaction. ItemID is the world-item id (ground id + GroundItemIDOffset); State
// is the requested gate state. Inbound it is an open request; the server echoes the
// same body to nearby clients to reflect the new gate state (GridMulticast).
type MsgUpdateItemBody struct {
	ItemID int32
	State  int32
}

// MsgUpdateItemBodySize is the body length.
const MsgUpdateItemBodySize = 8

// Decode parses an MSG_UpdateItem body.
func (m *MsgUpdateItemBody) Decode(b []byte) error {
	if len(b) < MsgUpdateItemBodySize {
		return fmt.Errorf("protocol: MsgUpdateItemBody.Decode: have %d, need %d", len(b), MsgUpdateItemBodySize)
	}
	m.ItemID = int32(le.Uint32(b[0:4]))
	m.State = int32(le.Uint32(b[4:8]))
	return nil
}

// Encode writes the MSG_UpdateItem body into a new slice.
func (m *MsgUpdateItemBody) Encode() []byte {
	b := make([]byte, MsgUpdateItemBodySize)
	le.PutUint32(b[0:4], uint32(m.ItemID))
	le.PutUint32(b[4:8], uint32(m.State))
	return b
}

// MsgAccountSecureBody — MSG_AccountSecure (C↔S, 0x0FDE), Basedef.h:1588-1595: the
// numeric PIN. NumericToken is the (legacy-plaintext) 6-char PIN; ChangeNumeric is
// 0 to verify, 1 to set/change. The PIN is never persisted in plaintext — the
// dbServer hashes it with argon2id (issue #120).
type MsgAccountSecureBody struct {
	NumericToken  [6]byte
	Unknown       [10]byte
	ChangeNumeric int32
}

// MsgAccountSecureBodySize is the body length.
const MsgAccountSecureBodySize = 20

// Decode parses an MSG_AccountSecure body.
func (m *MsgAccountSecureBody) Decode(b []byte) error {
	if len(b) < MsgAccountSecureBodySize {
		return fmt.Errorf("protocol: MsgAccountSecureBody.Decode: have %d, need %d", len(b), MsgAccountSecureBodySize)
	}
	copy(m.NumericToken[:], b[0:6])
	copy(m.Unknown[:], b[6:16])
	m.ChangeNumeric = int32(le.Uint32(b[16:20]))
	return nil
}

// Encode writes the MSG_AccountSecure body into a new slice.
func (m *MsgAccountSecureBody) Encode() []byte {
	b := make([]byte, MsgAccountSecureBodySize)
	copy(b[0:6], m.NumericToken[:])
	copy(b[6:16], m.Unknown[:])
	le.PutUint32(b[16:20], uint32(m.ChangeNumeric))
	return b
}

// PIN returns the numeric token as a string, trimmed at the first NUL. The PIN is
// verify/set input for the dbServer; it is never logged or persisted in plaintext.
func (m *MsgAccountSecureBody) PIN() string {
	return cTrimNUL(m.NumericToken[:])
}

// cTrimNUL returns the prefix of b up to the first NUL — a helper for turning
// fixed-size, NUL-padded char arrays (names, passwords) into Go strings at the
// handler boundary (Phase 4).
func cTrimNUL(b []byte) string {
	for i, c := range b {
		if c == 0 {
			return string(b[:i])
		}
	}
	return string(b)
}

// MsgPutoutSealBody — MSG_PutoutSeal (C→S, 0x03CC, Basedef.h:2356-2368): the
// MSG_UseItem fields followed by the restored character's new name.
type MsgPutoutSealBody struct {
	MsgUseItemBody
	MobName [16]byte
}

// MsgPutoutSealBodySize is the body length: the 22 UseItem bytes + MobName[16].
const MsgPutoutSealBodySize = MsgUseItemBodySize + 16

// Decode parses an MSG_PutoutSeal body.
func (m *MsgPutoutSealBody) Decode(b []byte) error {
	if len(b) < MsgPutoutSealBodySize {
		return fmt.Errorf("protocol: MsgPutoutSealBody.Decode: have %d, need %d", len(b), MsgPutoutSealBodySize)
	}
	if err := m.MsgUseItemBody.Decode(b); err != nil {
		return err
	}
	copy(m.MobName[:], b[MsgUseItemBodySize:MsgPutoutSealBodySize])
	return nil
}

// Encode writes the MSG_PutoutSeal body into a new slice.
func (m *MsgPutoutSealBody) Encode() []byte {
	b := make([]byte, MsgPutoutSealBodySize)
	copy(b, m.MsgUseItemBody.Encode())
	copy(b[MsgUseItemBodySize:], m.MobName[:])
	return b
}

// EncodeCNFDBCapsuleInfoBody builds MSG_CNFDBCapsuleInfo (Basedef.h:1781): Index
// then STRUCT_SEALOFSOUL's 15 int32 fields, Read = 1 first.
func EncodeCNFDBCapsuleInfoBody(index int32, fields [14]int32) []byte {
	b := make([]byte, 4+15*4)
	le.PutUint32(b[0:4], uint32(index))
	le.PutUint32(b[4:8], 1) // Capsule.Read
	for i, v := range fields {
		le.PutUint32(b[8+4*i:], uint32(v))
	}
	return b
}
