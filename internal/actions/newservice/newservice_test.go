package newservice

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Drafteame/draft/internal/data"
	"github.com/Drafteame/draft/internal/dtos"
	"github.com/Drafteame/draft/internal/templates"
)

func draftDeployInput(servicePath string, customDomain bool) dtos.ServiceInput {
	return dtos.ServiceInput{
		PackageName:           "github.com/Drafteame/api",
		ServiceFramework:      templates.FrameworkDraftDeploy,
		ServiceName:           "testsvc",
		NormalizedServiceName: "testsvc",
		ServicePath:           servicePath,
		ServicePackage:        "testsvc",
		LambdaName:            "helloworld",
		LambdaType:            "plain",
		CustomDomain:          customDomain,
		DomainPath:            "testsvc",
		NextImportTag:         data.NextImportTag,
		NextLambdaImportTag:   data.NextLambdaImportTag,
		NextPklResourceTag:    data.NextPklResourceTag,
		NextPklHTTPAPITag:     data.NextPklHTTPAPITag,
		ReservedConcurrency:   "medium.http",
	}
}

func TestExecDraftDeployService(t *testing.T) {
	data.Flags.NoSentry = true

	resolved := ""
	resolvePkl = func(path string) error {
		resolved = path
		return nil
	}

	servicePath := filepath.Join(t.TempDir(), "services", "testsvc")

	require.NoError(t, New(draftDeployInput(servicePath, false)).Exec())

	for _, f := range []string{
		"service.pkl", "PklProject", "deploy.yml", "deps.go",
		"config/app/app.pkl", "config/app/modules.pkl",
		"cmd/plain/helloworld/main.go", "cmd/plain/helloworld/lambda-config.pkl",
		"cmd/plain/helloworld/handler/bootstrap.go",
	} {
		assert.FileExists(t, filepath.Join(servicePath, f))
	}

	for _, f := range []string{
		"serverless.yml", "package.json", "config/sls", "cmd/plain/helloworld/lambda-config.yml",
	} {
		assert.NoFileExists(t, filepath.Join(servicePath, f))
	}

	assert.Equal(t, servicePath, resolved)
}
