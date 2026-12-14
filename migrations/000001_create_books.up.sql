-- books is the one resource this API stores.
--
-- BIGSERIAL makes id a bigint and creates a sequence. Postgres fills id
-- on INSERT, which is what you see in pgAdmin as books_id_seq. The API
-- still returns that number as a JSON string ("1", "2", ...).
--
-- created_at and updated_at are timestamptz: an absolute instant, not a
-- clock-face time that depends on the server's time zone. now() is the
-- database clock. Title and author length are checked in Go before insert.
CREATE TABLE books (
    id BIGSERIAL PRIMARY KEY,
    title TEXT NOT NULL,
    author TEXT NOT NULL,
    year INTEGER NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
