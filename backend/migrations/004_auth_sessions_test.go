package migrations

import (
	_ "embed"
	"os"
	"strings"
	"testing"
)

//go:embed 004_auth_sessions.sql
var authSessionsMigration string

//go:embed 005_vehicle_status_permission.sql
var vehicleStatusPermissionMigration string

func TestAuthSessionsMigrationUsesNarrowRuntimePrivileges(t *testing.T) {
	for _, expected := range []string{
		"CREATE TABLE public.auth_sessions",
		"token_hash BYTEA PRIMARY KEY CHECK (octet_length(token_hash) = 32)",
		"created_at TIMESTAMPTZ NOT NULL",
		"expires_at TIMESTAMPTZ NOT NULL",
		"revoked_at TIMESTAMPTZ",
		"CREATE FUNCTION public.revoke_auth_session(p_token_hash BYTEA)",
		"CREATE FUNCTION public.cleanup_expired_auth_sessions()",
		"expires_at <= CURRENT_TIMESTAMP",
		"GRANT SELECT, INSERT ON TABLE public.auth_sessions TO mapup_app",
		"GRANT EXECUTE ON FUNCTION public.revoke_auth_session(BYTEA) TO mapup_app",
		"GRANT EXECUTE ON FUNCTION public.cleanup_expired_auth_sessions() TO mapup_app",
	} {
		if !strings.Contains(authSessionsMigration, expected) {
			t.Errorf("migration is missing %q", expected)
		}
	}
	for _, forbidden := range []string{
		"GRANT UPDATE ON TABLE public.auth_sessions",
		"GRANT DELETE ON TABLE public.auth_sessions",
		"GRANT ALL ON TABLE public.auth_sessions",
	} {
		if strings.Contains(authSessionsMigration, forbidden) {
			t.Errorf("migration contains broad privilege %q", forbidden)
		}
	}
}

func TestVehicleStatusPermissionMigrationIsColumnScoped(t *testing.T) {
	if !strings.Contains(vehicleStatusPermissionMigration, "GRANT UPDATE (status) ON TABLE public.vehicles TO mapup_app") {
		t.Fatal("migration is missing the vehicle status column grant")
	}
	for _, forbidden := range []string{
		"GRANT UPDATE ON TABLE public.vehicles",
		"GRANT ALL ON TABLE public.vehicles",
	} {
		if strings.Contains(vehicleStatusPermissionMigration, forbidden) {
			t.Errorf("migration contains broad privilege %q", forbidden)
		}
	}
}

func TestRuntimeRoleInitializationIncludesConditionalSessionGrants(t *testing.T) {
	roleInit, err := os.ReadFile("../docker/init/002z_create_app_role.sql")
	if err != nil {
		t.Fatalf("read role initialization script: %v", err)
	}
	for _, expected := range []string{
		"GRANT CREATE ON SCHEMA public TO mapup_app",
		"to_regclass('public.auth_sessions')",
		"GRANT SELECT, INSERT ON TABLE public.auth_sessions TO mapup_app",
		"to_regprocedure('public.revoke_auth_session(bytea)')",
		"GRANT EXECUTE ON FUNCTION public.revoke_auth_session(bytea) TO mapup_app",
		"to_regprocedure('public.cleanup_expired_auth_sessions()')",
		"GRANT EXECUTE ON FUNCTION public.cleanup_expired_auth_sessions() TO mapup_app",
	} {
		if !strings.Contains(string(roleInit), expected) {
			t.Errorf("role initialization is missing %q", expected)
		}
	}
}
