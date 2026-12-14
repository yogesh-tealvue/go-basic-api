-- Undo 000001. Dropping the table deletes every book.
-- golang-migrate records the rollback in schema_migrations; this file
-- only removes the table this migration created.
DROP TABLE books;
