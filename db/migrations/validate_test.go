package migrations

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func migrationFS(files map[string]string) fstest.MapFS {
	fsys := fstest.MapFS{}
	for name, content := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(content)}
	}
	return fsys
}

func TestValidateFS_AcceptsValidMigrations(t *testing.T) {
	fsys := migrationFS(map[string]string{
		"20260101000000_create_users.up.sql":   "CREATE TABLE users ();",
		"20260101000000_create_users.down.sql": "DROP TABLE users;",
		"20260101000001_add_email.up.sql":      "ALTER TABLE users ADD COLUMN email text;",
		"20260101000001_add_email.down.sql":    "ALTER TABLE users DROP COLUMN email;",
	})

	require.NoError(t, validateFS(fsys))
}

func TestValidateFS_RejectsDuplicateTimestampPrefix(t *testing.T) {
	fsys := migrationFS(map[string]string{
		"20260101000000_create_users.up.sql":   "CREATE TABLE users ();",
		"20260101000000_create_users.down.sql": "DROP TABLE users;",
		"20260101000000_add_email.up.sql":      "ALTER TABLE users ADD COLUMN email text;",
		"20260101000000_add_email.down.sql":    "ALTER TABLE users DROP COLUMN email;",
	})

	err := validateFS(fsys)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "20260101000000")
	assert.Contains(t, err.Error(), "20260101000000_create_users.up.sql")
	assert.Contains(t, err.Error(), "20260101000000_add_email.up.sql")
}

func TestValidateFS_RejectsInvalidFileNames(t *testing.T) {
	tests := []struct {
		name   string
		fname  string
		reason string
	}{
		{"short prefix", "202601010000_Users.up.sql", "invalid name"},
		{"missing prefix", "create_users.up.sql", "invalid name"},
		{"uppercase name", "20260101000000_Create_Users.up.sql", "invalid name"},
		{"dot in name", "20260101000000_create.users.up.sql", "invalid name"},
		{"missing direction", "20260101000000_create_users.sql", "invalid name"},
		{"invalid timestamp", "20261301000000_create_users.up.sql", "not a valid YYYYMMDDHHMMSS"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fsys := migrationFS(map[string]string{tt.fname: "-- migration"})

			err := validateFS(fsys)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.reason)
		})
	}
}

func TestValidateFS_RejectsMissingCounterpart(t *testing.T) {
	fsys := migrationFS(map[string]string{
		"20260101000000_create_users.up.sql": "CREATE TABLE users ();",
	})

	err := validateFS(fsys)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "missing 20260101000000_create_users.down.sql")
}

func TestValidateFS_MergesErrors(t *testing.T) {
	fsys := migrationFS(map[string]string{
		"20260101000000_create_users.up.sql":   "CREATE TABLE users ();",
		"20260101000000_create_users.down.sql": "DROP TABLE users;",
		"bad_name.up.sql":                      "-- migration",
	})

	err := validateFS(fsys)
	require.Error(t, err)
	assert.True(t, strings.Contains(err.Error(), "bad_name.up.sql"))
}

func TestValidate_EmbeddedMigrations(t *testing.T) {
	require.NoError(t, Validate())
}
