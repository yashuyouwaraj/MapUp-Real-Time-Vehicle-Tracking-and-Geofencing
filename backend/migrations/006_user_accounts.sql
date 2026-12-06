CREATE TABLE public.user_accounts (
    id TEXT PRIMARY KEY DEFAULT ('usr_' || gen_random_uuid()::TEXT),
    username TEXT NOT NULL,
    username_normalized TEXT GENERATED ALWAYS AS (lower(btrim(username))) STORED,
    email TEXT NOT NULL,
    email_normalized TEXT GENERATED ALWAYS AS (lower(btrim(email))) STORED,
    password_hash TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT user_accounts_username_normalized_key UNIQUE (username_normalized),
    CONSTRAINT user_accounts_email_normalized_key UNIQUE (email_normalized),
    CONSTRAINT user_accounts_username_length CHECK (char_length(username) BETWEEN 3 AND 32),
    CONSTRAINT user_accounts_email_length CHECK (char_length(email) BETWEEN 3 AND 254),
    CONSTRAINT user_accounts_password_hash_length CHECK (char_length(password_hash) BETWEEN 50 AND 100)
);

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'mapup_app') THEN
        EXECUTE 'GRANT SELECT, INSERT ON TABLE public.user_accounts TO mapup_app';
    END IF;
END
$$;
