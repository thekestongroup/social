-- Closing a chat: off your list (under Closed chats) until there's a new
-- message in it, or you open it again.
ALTER TABLE chat_members ADD COLUMN closed_at TIMESTAMPTZ;
