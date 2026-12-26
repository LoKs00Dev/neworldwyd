-- Ban with an end date (legacy account Year/YearDay, CFileDB.cpp:646-660). NULL = none.
ALTER TABLE account ADD COLUMN IF NOT EXISTS blocked_until TIMESTAMPTZ;
