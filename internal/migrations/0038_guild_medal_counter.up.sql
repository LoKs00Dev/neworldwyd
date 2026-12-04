-- GuildCounter of Guild.txt: the serial stamped on each Medalha do Mestre (509)
-- (_MSG_Buy.cpp:208-231). The shipped file starts it at 1.
CREATE TABLE guild_medal_counter (
    id      smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    counter integer  NOT NULL CHECK (counter BETWEEN 1 AND 4095)
);
INSERT INTO guild_medal_counter (id, counter) VALUES (1, 1);
