-- extra.Hold: EXP owed after deaths, paid by the next kill EXP (MobKilled.cpp:557-571, 3248-3256).
ALTER TABLE character ADD COLUMN IF NOT EXISTS exp_hold BIGINT NOT NULL DEFAULT 0;
