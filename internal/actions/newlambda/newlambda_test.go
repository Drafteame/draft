package newlambda

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Drafteame/draft/internal/data"
	"github.com/Drafteame/draft/internal/dtos"
	"github.com/Drafteame/draft/internal/templates"
)

const servicePklFixture = `name = "testsvc"
resources = new resourcesPkg.Resources {
  role = new resourcesPkg.Role {}
  ` + data.NextPklResourceTag + `
}

` + data.NextPklHTTPAPITag + `

functions = new Mapping {}
`

func setupDraftDeployService(t *testing.T, servicePkl string) string {
	t.Helper()

	servicePath := filepath.Join(t.TempDir(), "services", "testsvc")
	require.NoError(t, os.MkdirAll(servicePath, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(servicePath, "service.pkl"), []byte(servicePkl), 0o644))

	deps := "package testsvc\n\nimport (\n\t" + data.NextImportTag + "\n)\n"
	require.NoError(t, os.WriteFile(filepath.Join(servicePath, "deps.go"), []byte(deps), 0o644))

	return servicePath
}

func lambdaInput(servicePath, lambdaType string) dtos.LambdaInput {
	return dtos.LambdaInput{
		PackageName:         "github.com/Drafteame/api",
		ServicePath:         servicePath,
		ServiceName:         "testsvc",
		LambdaName:          "worker",
		LambdaType:          lambdaType,
		QueueARN:            "arn:aws:sqs:us-east-2:123456789012:test-queue",
		HTTPPathAPIGateway:  "/items/{id}",
		HTTPMethod:          "GET",
		CronExpression:      "rate(1 hour)",
		NextImportTag:       data.NextImportTag,
		NextLambdaImportTag: data.NextLambdaImportTag,
		ReservedConcurrency: "low.eventDriven",
	}
}

func loadTemplates(t *testing.T, nl *NewLambda) {
	t.Helper()

	tmpl, err := templates.NewLambdaTemplates(nl.input)
	require.NoError(t, err)

	nl.tmpl = tmpl
}

// createLambda runs the creation steps that need no formatter binary.
func createLambda(t *testing.T, input dtos.LambdaInput) *NewLambda {
	t.Helper()

	nl := New(input)
	loadTemplates(t, nl)
	require.NoError(t, nl.preCreate())
	require.NoError(t, nl.exec())
	require.NoError(t, nl.addToDepsGo())

	if nl.draftDeploy {
		require.NoError(t, nl.addHTTPAPIToServicePkl())
	}

	return nl
}

func TestDraftDeployServiceGetsLambdaConfigPkl(t *testing.T) {
	for _, lambdaType := range []string{"plain", "http", "sqs", "snssqs", "cron"} {
		t.Run(lambdaType, func(t *testing.T) {
			servicePath := setupDraftDeployService(t, servicePklFixture)
			input := lambdaInput(servicePath, lambdaType)

			nl := createLambda(t, input)
			assert.True(t, nl.draftDeploy)

			dir := filepath.Join(servicePath, "cmd", lambdaType, "worker")
			assert.FileExists(t, filepath.Join(dir, "lambda-config.pkl"))
			assert.NoFileExists(t, filepath.Join(dir, "lambda-config.yml"))
			assert.FileExists(t, filepath.Join(dir, "main.go"))
		})
	}
}

func TestDraftDeployHTTPLambdaDeclaresTheAPIOnce(t *testing.T) {
	servicePath := setupDraftDeployService(t, servicePklFixture)

	createLambda(t, lambdaInput(servicePath, "http"))
	first, err := os.ReadFile(filepath.Join(servicePath, "service.pkl"))
	require.NoError(t, err)

	assert.Contains(t, string(first), "httpApi = new httpApiPkg.HttpApi")
	assert.Contains(t, string(first), `managedBy = "draft-deploy"`)
	// Both tags stay for the next lambda.
	assert.Contains(t, string(first), data.NextPklResourceTag)
	assert.Contains(t, string(first), data.NextPklHTTPAPITag)

	second := lambdaInput(servicePath, "http")
	second.LambdaName = "other"
	createLambda(t, second)

	again, err := os.ReadFile(filepath.Join(servicePath, "service.pkl"))
	require.NoError(t, err)
	assert.Equal(t, string(first), string(again))
}

func TestDraftDeployNonHTTPLambdaLeavesServicePklAlone(t *testing.T) {
	servicePath := setupDraftDeployService(t, servicePklFixture)

	createLambda(t, lambdaInput(servicePath, "sqs"))

	got, err := os.ReadFile(filepath.Join(servicePath, "service.pkl"))
	require.NoError(t, err)
	assert.Equal(t, servicePklFixture, string(got))
}

func TestDraftDeployHTTPLambdaNeedsTheTags(t *testing.T) {
	servicePath := setupDraftDeployService(t, "name = \"testsvc\"\n")

	nl := New(lambdaInput(servicePath, "http"))
	loadTemplates(t, nl)
	require.NoError(t, nl.exec())

	assert.ErrorContains(t, nl.addHTTPAPIToServicePkl(), "declare the HTTP API by hand")
}

func TestServerlessServiceKeepsLambdaConfigYAML(t *testing.T) {
	servicePath := filepath.Join(t.TempDir(), "services", "testsvc")
	require.NoError(t, os.MkdirAll(servicePath, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(servicePath, "serverless.yml"), []byte("service: testsvc\n"), 0o644))

	nl := New(lambdaInput(servicePath, "sqs"))
	loadTemplates(t, nl)
	require.NoError(t, nl.exec())

	assert.False(t, nl.draftDeploy)
	assert.FileExists(t, filepath.Join(servicePath, "cmd", "sqs", "worker", "lambda-config.yml"))
	assert.NoFileExists(t, filepath.Join(servicePath, "cmd", "sqs", "worker", "lambda-config.pkl"))
}
