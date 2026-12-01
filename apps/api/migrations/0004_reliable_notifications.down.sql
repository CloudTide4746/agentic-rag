-- Destructive: only after stopping API/Worker and backing up ALL new data.
-- Prefer reverting binaries while preserving these tables during incidents.
DROP TABLE notifications;
DROP TABLE processed_messages;
DROP TABLE outbox_events;
