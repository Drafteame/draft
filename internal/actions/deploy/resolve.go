package deploy

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/Drafteame/draft/internal/pkg/exec"
	"github.com/Drafteame/draft/internal/pkg/files"
)

const (
	serverlessFile = "serverless.yml"
	pklServiceFile = "service.pkl"
)

// pklNamePattern matches a top-level literal `name = "..."` in service.pkl
// (same rule draft-deploy uses to find a service by name).
var pklNamePattern = regexp.MustCompile(`(?m)^name\s*=\s*"([^"]+)"`)

var (
	gitRootOnce      sync.Once
	cachedGitRoot    string
	cachedGitRootErr error
)

// service is a resolved service: its directory, the tool that deploys it for the
// stage and its name (as declared in serverless.yml or service.pkl, or the
// SERVICE_NAME of deploy.yml for an ECS service).
type service struct {
	Dir  string
	Name string
	Tool tool
}

// serviceMatch is one serverless.yml, service.pkl or ECS deploy.yml declaring the searched name.
type serviceMatch struct {
	Dir  string
	Tool tool // the tool that owns the file that matched
}

// resolveService resolves a service name or path for a stage.
// If arg is an existing directory it is used directly. Otherwise the git root is
// searched for a serverless.yml with `service: <arg>`, a service.pkl with
// `name = "<arg>"` or a deploy.yml of type ecs-go with `SERVICE_NAME: <arg>`.
// When several kinds match, deploy.yml decides which one wins.
func resolveService(arg, stage string) (service, error) {
	if absPath, err := filepath.Abs(arg); err == nil && isDir(absPath) {
		t, err := toolOf(absPath, stage)
		if err != nil {
			return service{}, err
		}
		return service{Dir: absPath, Name: declaredName(absPath, t), Tool: t}, nil
	}

	gitRoot, err := getGitRoot()
	if err != nil {
		return service{}, fmt.Errorf("failed to find git root: %w", err)
	}

	matches, err := findServiceByName(gitRoot, arg)
	if err != nil {
		return service{}, err
	}

	chosen, err := pickMatch(arg, stage, matches)
	if err != nil {
		return service{}, err
	}

	t, err := toolOf(chosen.Dir, stage)
	if err != nil {
		return service{}, err
	}
	return service{Dir: chosen.Dir, Name: arg, Tool: t}, nil
}

// pickMatch chooses the match of name. With several matches, the one whose kind
// agrees with the deploy.yml type of its directory wins.
func pickMatch(name, stage string, matches []serviceMatch) (serviceMatch, error) {
	if len(matches) == 0 {
		return serviceMatch{}, fmt.Errorf(
			"service %q not found (no %s with service: %s, no %s with name = %q and no %s of type %s with SERVICE_NAME: %s)",
			name, serverlessFile, name, pklServiceFile, name, deployFile, typeECSGo, name,
		)
	}
	if len(matches) == 1 {
		return matches[0], nil
	}

	var agreeing []serviceMatch
	for _, m := range matches {
		t, err := toolOf(m.Dir, stage)
		if err == nil && t == m.Tool {
			agreeing = append(agreeing, m)
		}
	}
	if len(agreeing) == 1 {
		return agreeing[0], nil
	}

	return serviceMatch{}, fmt.Errorf("service %q is ambiguous, found in:\n  %s", name, describeMatches(matches))
}

func describeMatches(matches []serviceMatch) string {
	lines := make([]string, 0, len(matches))
	for _, m := range matches {
		lines = append(lines, filepath.Join(m.Dir, toolFile(m.Tool)))
	}
	return strings.Join(lines, "\n  ")
}

// toolFile is the file that declares the name of a service of the tool.
func toolFile(t tool) string {
	switch t {
	case toolDraftDeploy:
		return pklServiceFile
	case toolECS:
		return deployFile
	default:
		return serverlessFile
	}
}

// declaredName reads the service name from the file of the tool, falling back to
// the directory name when it cannot be read.
func declaredName(dir string, t tool) string {
	var name string
	switch t {
	case toolDraftDeploy:
		name = pklServiceName(filepath.Join(dir, pklServiceFile))
	case toolECS:
		name, _ = deployServiceName(dir)
	default:
		if n, err := parseServiceName(filepath.Join(dir, serverlessFile)); err == nil {
			name = n
		}
	}
	if name == "" {
		return filepath.Base(dir)
	}
	return name
}

// getGitRoot returns the absolute path of the git repository root.
// The result is cached after the first call.
func getGitRoot() (string, error) {
	gitRootOnce.Do(func() {
		out, err := exec.Command("git rev-parse --show-toplevel")
		if err != nil {
			cachedGitRootErr = err
			return
		}
		cachedGitRoot = strings.TrimSpace(out)
	})
	return cachedGitRoot, cachedGitRootErr
}

// findServiceByName walks root looking for serverless.yml files where service: == name,
// service.pkl files where name = "<name>" and deploy.yml files of type ecs-go (for
// some stage) where SERVICE_NAME == name.
func findServiceByName(root, name string) ([]serviceMatch, error) {
	var matches []serviceMatch

	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil // skip unreadable entries
		}

		if d.IsDir() {
			switch d.Name() {
			case ".git", "node_modules", ".serverless", ".bin", ".worktrees", ".claude": // .claude/worktrees holds whole copies of the repository
				return filepath.SkipDir
			}
			return nil
		}

		switch d.Name() {
		case serverlessFile:
			if n, err := parseServiceName(path); err == nil && n == name {
				matches = append(matches, serviceMatch{Dir: filepath.Dir(path), Tool: toolServerless})
			}
		case pklServiceFile:
			if pklServiceName(path) == name {
				matches = append(matches, serviceMatch{Dir: filepath.Dir(path), Tool: toolDraftDeploy})
			}
		case deployFile:
			dir := filepath.Dir(path)
			if n, err := deployServiceName(dir); err == nil && n == name && declaresECS(dir) {
				matches = append(matches, serviceMatch{Dir: dir, Tool: toolECS})
			}
		}

		return nil
	})

	return matches, err
}

// pklServiceName returns the literal name declared in a service.pkl, or "".
func pklServiceName(path string) string {
	content, err := files.Read(path)
	if err != nil {
		return ""
	}
	m := pklNamePattern.FindSubmatch(content)
	if m == nil {
		return ""
	}
	return string(m[1])
}

// isDir returns true if path exists and is a directory.
func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
