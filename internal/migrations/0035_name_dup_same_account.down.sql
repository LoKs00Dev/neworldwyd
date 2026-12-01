ALTER TABLE character DROP CONSTRAINT IF EXISTS character_name_tier_other_account_excl;
CREATE UNIQUE INDEX IF NOT EXISTS character_name_class_master_idx
    ON character (name, class_master);
