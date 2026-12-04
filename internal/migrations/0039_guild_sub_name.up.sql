-- Name the leader gives a sub-guild on /subcreate; shown by "/<nick>".
ALTER TABLE guild_member ADD COLUMN sub_name TEXT NOT NULL DEFAULT '';
