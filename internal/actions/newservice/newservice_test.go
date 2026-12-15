package newservice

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

func TestCreateFiles_WritesPnpmFiles(t *testing.T) {
	t.Parallel()

	input := dtos.ServiceInput{
		PackageName:           "github.com/Drafteame/api",
		ServiceFramework:      "sls",
		ServiceName:           "testsvc",
		NormalizedServiceName: "testsvc",
		ServicePath:           t.TempDir(),
		ServicePackage:        "testsvc",
		LambdaName:            "helloworld",
		LambdaType:            "plain",
		FrameVersion:          "v2",
		ReservedConcurrency:   "medium.http",
		RoleName:              "Testsvc",
	}

	tmpl, err := templates.NewServiceTemplates(input)
	require.NoError(t, err)

	ns := &NewService{tmpl: tmpl, input: input}
	require.NoError(t, ns.createAllDirs())
	require.NoError(t, ns.createLambdaFolders())
	require.NoError(t, ns.createFiles())

	pkg, err := os.ReadFile(filepath.Join(input.ServicePath, "package.json"))
	require.NoError(t, err)
	assert.Contains(t, string(pkg), `"packageManager": "pnpm@`)
	assert.NotContains(t, string(pkg), `"overrides"`)

	ws, err := os.ReadFile(filepath.Join(input.ServicePath, "pnpm-workspace.yaml"))
	require.NoError(t, err)
	assert.Contains(t, string(ws), `"simple-git": "~3.33.0"`)
	assert.Contains(t, string(ws), "blockExoticSubdeps: true")
	assert.Contains(t, string(ws), "serverless: false")

	assert.NoFileExists(t, filepath.Join(input.ServicePath, "package-lock.json"))
}
