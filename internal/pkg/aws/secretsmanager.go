package aws

import (
	"context"
	"fmt"

	sdkaws "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
)

// SecretInput identifies a Secrets Manager secret and the credentials used to
// read it.
type SecretInput struct {
	Profile  string // shared config profile that owns the credentials
	Region   string
	SecretID string // secret name or ARN
}

// SecretValueGetter is the part of the Secrets Manager client that
// ReadSecretString uses.
type SecretValueGetter interface {
	GetSecretValue(ctx context.Context, params *secretsmanager.GetSecretValueInput,
		optFns ...func(*secretsmanager.Options)) (*secretsmanager.GetSecretValueOutput, error)
}

// GetSecretString returns the SecretString of a secret. Credentials are
// resolved from the shared config profile (~/.aws/config and
// ~/.aws/credentials), the same chain the AWS CLI uses.
func GetSecretString(ctx context.Context, input SecretInput) (string, error) {
	cfg, err := config.LoadDefaultConfig(ctx,
		config.WithSharedConfigProfile(input.Profile),
		config.WithRegion(input.Region),
	)
	if err != nil {
		return "", fmt.Errorf("could not load AWS profile %q: %w", input.Profile, err)
	}

	return ReadSecretString(ctx, secretsmanager.NewFromConfig(cfg), input.SecretID)
}

// ReadSecretString returns the SecretString of secretID read with client.
func ReadSecretString(ctx context.Context, client SecretValueGetter, secretID string) (string, error) {
	out, err := client.GetSecretValue(ctx, &secretsmanager.GetSecretValueInput{SecretId: sdkaws.String(secretID)})
	if err != nil {
		return "", fmt.Errorf("could not read secret %s: %w", secretID, err)
	}

	if out.SecretString == nil {
		return "", fmt.Errorf("secret %s has no string value", secretID)
	}

	return *out.SecretString, nil
}
