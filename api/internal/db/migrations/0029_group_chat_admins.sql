ALTER TABLE chat_members
    ADD COLUMN IF NOT EXISTS role text NOT NULL DEFAULT 'member' CHECK (role IN ('admin', 'member'));

ALTER TABLE chats
    ADD COLUMN IF NOT EXISTS icon_media_id uuid REFERENCES media(id) ON DELETE SET NULL;

-- Backfill existing group chats: creator becomes admin; if creator already left,
-- promote the earliest remaining member so no existing group lacks an admin.
UPDATE chat_members m
SET role = 'admin'
FROM chats c
WHERE m.chat_id = c.id AND c.is_group AND c.created_by = m.user_id;

WITH orphaned_groups AS (
    SELECT c.id AS chat_id
    FROM chats c
    WHERE c.is_group
      AND NOT EXISTS (SELECT 1 FROM chat_members a WHERE a.chat_id = c.id AND a.role = 'admin')
), first_members AS (
    SELECT DISTINCT ON (m.chat_id) m.chat_id, m.user_id
    FROM chat_members m
    JOIN orphaned_groups g ON g.chat_id = m.chat_id
    ORDER BY m.chat_id, m.joined_at ASC
)
UPDATE chat_members m
SET role = 'admin'
FROM first_members f
WHERE m.chat_id = f.chat_id AND m.user_id = f.user_id;
