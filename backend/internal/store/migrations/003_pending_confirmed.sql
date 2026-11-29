-- A confirmed change is kept for a while instead of deleted, so a retried
-- Yes (the reply was lost on a bad connection) answers "already saved"
-- instead of "nothing was changed", which would make the shopkeeper say it
-- again and count it twice.
ALTER TABLE pending ADD COLUMN confirmed_at INTEGER; -- NULL until confirmed
