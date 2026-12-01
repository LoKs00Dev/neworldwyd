-- Selo das Almas (EF_VOLATILE 206, _MSG_UseItem.cpp:5788): a Sub-Celestial is
-- sealed into a capsule and later restored, under a new name, into an empty slot
-- of whichever account holds the sealed item 3443 (it is tradeable). The legacy
-- wrote the STRUCT_MOB + MOBEXTRA to ./capsule/<n> (DBSrv/CFileDB.cpp:1709);
-- here the snapshot is the dbServer's own domain.Character as JSON, so it
-- round-trips through the same insert/save paths as any character.
-- The id rides in two EF 59 bytes of the item (hi, lo), so it must fit 16 bits.
CREATE TABLE capsule (
    id                INTEGER GENERATED ALWAYS AS IDENTITY (MINVALUE 1 MAXVALUE 65535) PRIMARY KEY,
    source_account_id BIGINT,
    snapshot          JSONB NOT NULL,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);
