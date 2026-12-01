ALTER TABLE account
    DROP COLUMN IF EXISTS daily_quest_index,
    DROP COLUMN IF EXISTS daily_quest_time,
    DROP COLUMN IF EXISTS daily_quest_count1,
    DROP COLUMN IF EXISTS daily_quest_count2,
    DROP COLUMN IF EXISTS daily_quest_count3;
