package migrations

import (
	_ "embed"
	"strings"
	"testing"
)

//go:embed 006_user_accounts.sql
var userAccountsMigration string

func TestUserAccountsMigrationAddsUniqueNormalizedCredentialsAndNarrowGrants(t *testing.T) {
	for _, expected := range []string{
		"CREATE TABLE public.user_accounts",
		"username_normalized TEXT GENERATED ALWAYS AS (lower(btrim(username))) STORED",
		"email_normalized TEXT GENERATED ALWAYS AS (lower(btrim(email))) STORED",
		"CONSTRAINT user_accounts_username_normalized_key UNIQUE (username_normalized)",
		"CONSTRAINT user_accounts_email_normalized_key UNIQUE (email_normalized)",
		"password_hash TEXT NOT NULL",
		"GRANT SELECT, INSERT ON TABLE public.user_accounts TO mapup_app",
	} {
		if !strings.Contains(userAccountsMigration, expected) {
			t.Errorf("account migration is missing %q", expected)
		}
	}
	for _, forbidden := range []string{"DROP TABLE", "TRUNCATE", "DELETE FROM", "UPDATE public.user_accounts"} {
		if strings.Contains(userAccountsMigration, forbidden) {
			t.Errorf("account migration contains data-destructive statement %q", forbidden)
		}
	}
}
