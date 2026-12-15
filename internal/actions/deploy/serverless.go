package deploy

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Drafteame/draft/internal/pkg/aws"
	"github.com/Drafteame/draft/internal/pkg/exec"
	"github.com/Drafteame/draft/internal/pkg/files"
)

const (
	serverlessPklFile  = "serverless.pkl"
	serverlessJSONFile = "serverless.json"
	pklProjectFile     = "PklProject"
	packageJSONFile    = "package.json"
	pnpmLockFile       = "pnpm-lock.yaml"
)

var (
	// shell runs a script with bash and returns its stdout; the output is not shown.
	shell = func(script string) (string, error) { return exec.Command(script) }

	// shellStream runs a script with bash showing its output in the terminal.
	shellStream = func(script string) error {
		_, err := exec.Command(script, exec.WithStdout(os.Stdout), exec.WithStderr(os.Stderr))
		return err
	}

	// getAccountID resolves the AWS account of a profile.
	getAccountID = aws.GetAccountID
)

// usesPkl reports whether a Serverless service is configured with serverless.pkl
// (rendered to serverless.json) instead of serverless.yml.
func usesPkl(dir string) bool {
	return files.Exists(filepath.Join(dir, serverlessPklFile)) && files.Exists(filepath.Join(dir, pklProjectFile))
}

// installCommand returns the command that installs the dependencies of a service:
// pnpm when it has a pnpm-lock.yaml, npm otherwise. Empty when it has no package.json.
func installCommand(dir string) string {
	if !files.Exists(filepath.Join(dir, packageJSONFile)) {
		return ""
	}
	if files.Exists(filepath.Join(dir, pnpmLockFile)) {
		return "pnpm install"
	}
	return "npm install"
}

// installDependencies installs the dependencies of a service, if it has any.
func installDependencies(dir string) error {
	cmd := installCommand(dir)
	if cmd == "" {
		return nil
	}
	if err := shellStream(fmt.Sprintf("cd %q && %s", dir, cmd)); err != nil {
		return fmt.Errorf("%s failed: %w", cmd, err)
	}
	return nil
}

// renderPkl renders serverless.pkl of a service to serverless.json for the stage.
func renderPkl(dir, stage string) error {
	script := fmt.Sprintf(
		`cd %q && env STAGE=%s pkl eval -f json -o %s --project-dir . %s`,
		dir, stage, serverlessJSONFile, serverlessPklFile,
	)
	if err := shellStream(script); err != nil {
		return fmt.Errorf("failed to render %s: %w", serverlessPklFile, err)
	}
	return nil
}

// serverlessServiceName reads the service name from serverless.json (rendered from
// serverless.pkl) or from serverless.yml.
func serverlessServiceName(dir string, pkl bool) (string, error) {
	if !pkl {
		return parseServiceName(filepath.Join(dir, serverlessFile))
	}
	content, err := files.Read(filepath.Join(dir, serverlessJSONFile))
	if err != nil {
		return "", fmt.Errorf("failed to read %s: %w", serverlessJSONFile, err)
	}
	var cfg struct {
		Service string `json:"service"`
	}
	if err := json.Unmarshal(content, &cfg); err != nil || cfg.Service == "" {
		return "", fmt.Errorf("could not find 'service' field in %s", serverlessJSONFile)
	}
	return cfg.Service, nil
}
