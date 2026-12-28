package aws

import (
	"context"
	"errors"
	"testing"

	sdkaws "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeSecretClient struct {
	gotID string
	out   *secretsmanager.GetSecretValueOutput
	err   error
}

func (f *fakeSecretClient) GetSecretValue(_ context.Context, params *secretsmanager.GetSecretValueInput,
	_ ...func(*secretsmanager.Options)) (*secretsmanager.GetSecretValueOutput, error) {
	f.gotID = sdkaws.ToString(params.SecretId)
	return f.out, f.err
}

func TestReadSecretString(t *testing.T) {
	client := &fakeSecretClient{out: &secretsmanager.GetSecretValueOutput{SecretString: sdkaws.String(`{"USER":"u"}`)}}

	got, err := ReadSecretString(context.Background(), client, "memorydb-vss-dev")
	require.NoError(t, err)

	assert.Equal(t, `{"USER":"u"}`, got)
	assert.Equal(t, "memorydb-vss-dev", client.gotID)
}

func TestReadSecretString_Errors(t *testing.T) {
	t.Run("API error names the secret", func(t *testing.T) {
		client := &fakeSecretClient{err: errors.New("AccessDeniedException")}

		_, err := ReadSecretString(context.Background(), client, "memorydb-vss-dev")
		require.EqualError(t, err, "could not read secret memorydb-vss-dev: AccessDeniedException")
	})

	t.Run("binary secret", func(t *testing.T) {
		client := &fakeSecretClient{out: &secretsmanager.GetSecretValueOutput{SecretBinary: []byte{1}}}

		_, err := ReadSecretString(context.Background(), client, "memorydb-vss-dev")
		require.EqualError(t, err, "secret memorydb-vss-dev has no string value")
	})
}
