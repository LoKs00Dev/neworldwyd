-- The legacy starts every village at 5% (Basedef.cpp g_pGuildZone, Guild.txt).
-- The rows were seeded with 0 while the game ignored the column; no zone could
-- have chosen 0 yet, since only an owning guild changes the tax.
ALTER TABLE guild_zone ALTER COLUMN city_tax SET DEFAULT 5;
UPDATE guild_zone SET city_tax = 5 WHERE city_tax = 0 AND charge_guild = 0;
