-- Away is now worked out from every device together: used_until is a little
-- after the last time any of them was in use (shown, with input in the last
-- few minutes). Open but not in use since: away. The old away flag (one
-- device's word for all of them) is no longer used; it's left for the
-- version still running while this one rolls out.
ALTER TABLE users ADD COLUMN used_until TIMESTAMPTZ;
