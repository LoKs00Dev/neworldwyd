-- Pedras da Troca: a name swap must always happen, even when it leaves two
-- characters of the SAME account with the same name in the same tier (e.g. the
-- Mortal twin of an Arch). Names stay unique per tier ACROSS accounts: the
-- exclusion constraint only rejects an equal (name, class_master) owned by a
-- different account_id.
CREATE EXTENSION IF NOT EXISTS btree_gist;
DROP INDEX IF EXISTS character_name_class_master_idx;
ALTER TABLE character ADD CONSTRAINT character_name_tier_other_account_excl
    EXCLUDE USING gist (name WITH =, class_master WITH =, account_id WITH <>);
