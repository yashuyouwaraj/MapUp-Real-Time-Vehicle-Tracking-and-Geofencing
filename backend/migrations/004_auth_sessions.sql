BEGIN;

CREATE TABLE public.auth_sessions (
    token_hash BYTEA PRIMARY KEY CHECK (octet_length(token_hash) = 32),
    created_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    CONSTRAINT auth_sessions_expiry_after_creation
        CHECK (expires_at > created_at)
);

CREATE INDEX auth_sessions_expires_at_idx
    ON public.auth_sessions (expires_at);

CREATE FUNCTION public.revoke_auth_session(p_token_hash BYTEA)
RETURNS BOOLEAN
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    did_revoke BOOLEAN;
BEGIN
    UPDATE public.auth_sessions
    SET revoked_at = CURRENT_TIMESTAMP
    WHERE token_hash = p_token_hash
      AND octet_length(p_token_hash) = 32
      AND revoked_at IS NULL
      AND expires_at > CURRENT_TIMESTAMP;
    did_revoke := FOUND;
    RETURN did_revoke;
END
$$;

CREATE FUNCTION public.cleanup_expired_auth_sessions()
RETURNS BIGINT
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    deleted_count BIGINT;
BEGIN
    DELETE FROM public.auth_sessions
    WHERE expires_at <= CURRENT_TIMESTAMP;
    GET DIAGNOSTICS deleted_count = ROW_COUNT;
    RETURN deleted_count;
END
$$;

REVOKE ALL ON FUNCTION public.revoke_auth_session(BYTEA) FROM PUBLIC;
REVOKE ALL ON FUNCTION public.cleanup_expired_auth_sessions() FROM PUBLIC;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'mapup_app') THEN
        EXECUTE 'GRANT SELECT, INSERT ON TABLE public.auth_sessions TO mapup_app';
        EXECUTE 'GRANT EXECUTE ON FUNCTION public.revoke_auth_session(BYTEA) TO mapup_app';
        EXECUTE 'GRANT EXECUTE ON FUNCTION public.cleanup_expired_auth_sessions() TO mapup_app';
    END IF;
END
$$;

COMMIT;
