package connect

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Drafteame/draft/internal/pkg/aws"
)

// testPass is the PASS of the stubbed secrets: nothing draft returns or
// prints may contain it.
const testPass = "s3cr3t-pass"

func stubSecret(t *testing.T, raw string, err error) *aws.SecretInput {
	t.Helper()

	var got aws.SecretInput

	orig := getSecretString
	getSecretString = func(_ context.Context, input aws.SecretInput) (string, error) {
		got = input
		return raw, err
	}

	t.Cleanup(func() { getSecretString = orig })

	return &got
}

func memoryDBTestConnection() ResolvedConnection {
	return ResolvedConnection{
		DBType:     "redis",
		Name:       "osb-validation-state-dev",
		Env:        "dev",
		Bastion:    BastionConfig{Target: "i-dev", Profile: "draftea-dev", Region: "us-east-2"},
		RemotePort: 6379,
		LocalPort:  56160,
		MemoryDB:   true,
		Secret:     "memorydb-osb-validation-state-dev",
	}
}

func TestResolveMemoryDB(t *testing.T) {
	const host = "clustercfg.osb-validation-state-dev.6erhpv.memorydb.us-east-2.amazonaws.com"

	tests := []struct {
		name     string
		raw      string
		wantPort int
		wantUser string
	}{
		{
			name:     "host, port and user from the secret",
			raw:      `{"ADDR":"` + host + `","PORT":"6380","USER":"osb-validation-state-dev","PASS":"` + testPass + `"}`,
			wantPort: 6380,
			wantUser: "osb-validation-state-dev",
		},
		{
			name:     "empty PORT keeps the default port",
			raw:      `{"ADDR":"` + host + `","PORT":"","USER":"osb-validation-state-dev","PASS":"` + testPass + `"}`,
			wantPort: 6379,
			wantUser: "osb-validation-state-dev",
		},
		{
			name:     "open-access cluster has no user",
			raw:      `{"ADDR":"` + host + `","PORT":"6379","USER":"","PASS":""}`,
			wantPort: 6379,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotInput := stubSecret(t, tt.raw, nil)

			got, user, err := resolveMemoryDB(memoryDBTestConnection())
			require.NoError(t, err)

			assert.Equal(t, aws.SecretInput{
				Profile:  "draftea-dev",
				Region:   "us-east-2",
				SecretID: "memorydb-osb-validation-state-dev",
			}, *gotInput, "the secret is read with the bastion profile and region")

			assert.Equal(t, host, got.Host)
			assert.Equal(t, tt.wantPort, got.RemotePort)
			assert.Equal(t, tt.wantUser, user)
			assert.Equal(t, 56160, got.LocalPort, "the local port stays the configured one")
			assert.NotContains(t, user+got.Host+got.Secret, testPass)
		})
	}
}

func TestResolveMemoryDB_Errors(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		readErr error
		wantErr string
	}{
		{
			name:    "the read error is returned as is",
			readErr: errors.New("could not read secret memorydb-osb-validation-state-dev: AccessDeniedException"),
			wantErr: "could not read secret memorydb-osb-validation-state-dev: AccessDeniedException",
		},
		{
			name:    "not JSON, without quoting the secret",
			raw:     `ADDR=x PASS=` + testPass,
			wantErr: "secret memorydb-osb-validation-state-dev is not a JSON object with string ADDR, PORT and USER",
		},
		{
			name:    "numeric PORT, without quoting the secret",
			raw:     `{"ADDR":"h","PORT":6379,"USER":"u","PASS":"` + testPass + `"}`,
			wantErr: "secret memorydb-osb-validation-state-dev is not a JSON object with string ADDR, PORT and USER",
		},
		{
			name:    "missing ADDR",
			raw:     `{"PORT":"6379","USER":"u","PASS":"` + testPass + `"}`,
			wantErr: "secret memorydb-osb-validation-state-dev has no ADDR",
		},
		{
			name:    "invalid PORT",
			raw:     `{"ADDR":"h","PORT":"70000","USER":"u","PASS":"` + testPass + `"}`,
			wantErr: `secret memorydb-osb-validation-state-dev has an invalid PORT "70000"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stubSecret(t, tt.raw, tt.readErr)

			_, _, err := resolveMemoryDB(memoryDBTestConnection())
			require.EqualError(t, err, tt.wantErr)
			assert.NotContains(t, err.Error(), testPass)
		})
	}
}

func TestMemoryDBConnectCommand(t *testing.T) {
	conn := memoryDBTestConnection()

	t.Run("with an ACL user the password is read inside the command", func(t *testing.T) {
		got := memoryDBConnectCommand(conn, 56160, "osb-validation-state-dev")

		assert.Equal(t, `REDISCLI_AUTH="$(aws secretsmanager get-secret-value --profile draftea-dev --region us-east-2 `+
			`--secret-id memorydb-osb-validation-state-dev --query SecretString --output text | jq -r .PASS)" `+
			`redis-cli -p 56160 --tls --insecure --user osb-validation-state-dev`, got)
	})

	t.Run("open-access has no auth, like serverless", func(t *testing.T) {
		assert.Equal(t, "redis-cli -p 56160 --tls --insecure", memoryDBConnectCommand(conn, 56160, ""))
	})

	t.Run("uses the local port it is given", func(t *testing.T) {
		assert.Contains(t, memoryDBConnectCommand(conn, 15000, "u"), "redis-cli -p 15000 ")
	})

	t.Run("odd values are shell quoted", func(t *testing.T) {
		odd := conn
		odd.Bastion.Profile = "my profile"

		got := memoryDBConnectCommand(odd, 56160, "o'brien")

		assert.Contains(t, got, "--profile 'my profile' ")
		assert.Contains(t, got, `--user 'o'\''brien'`)
	})
}

func TestStartOutputNeverHasThePassword(t *testing.T) {
	stubSecret(t, `{"ADDR":"h","PORT":"6379","USER":"u","PASS":"`+testPass+`"}`, nil)

	got, user, err := resolveMemoryDB(memoryDBTestConnection())
	require.NoError(t, err)

	assert.NotContains(t, memoryDBConnectCommand(got, got.LocalPort, user), testPass)
}
