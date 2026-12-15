package deploy

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	osexec "os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/Drafteame/draft/internal/pkg/log"
)

// Services deployed with draft-deploy are not deployed from a laptop: the recoverable mode needs a CI run (its run id owns the
// lease, and a takeover asks GitHub whether that run is still alive). `draft` dispatches the manual redeploy workflow of the
// api repository for the current branch instead.
const (
	workflowRepo = "Drafteame/api"
	workflowFile = "deploy_manual_all.yml"
	// workflowRef is where the workflow file runs from: the workflow validates its own ref (prod needs main) and takes the
	// branch to deploy as an input.
	workflowRef = "main"

	runLookups     = 6
	runLookupEvery = 5 * time.Second
)

var runURLPattern = regexp.MustCompile(`https://github\.com/` + regexp.QuoteMeta(workflowRepo) + `/actions/runs/(\d+)`)

// Options are the per-invocation settings of a deploy command.
type Options struct {
	// Watch follows the dispatched run with `gh run watch` and ends with its exit code.
	Watch bool
	// Safe dispatches the workflow with deploy_mode=safe: dev watches CloudWatch for 60 s after 100% and rolls back on an error.
	Safe bool
	// Yes skips the question asked before replacing a version someone else deployed recently.
	Yes bool
}

// ExitError carries the exit code a command has to end with.
type ExitError struct {
	Code int
	Err  error
}

func (e *ExitError) Error() string { return e.Err.Error() }
func (e *ExitError) Unwrap() error { return e.Err }

// Seams replaced in tests: nothing there may run git or gh.
var (
	// runCmd runs a command and returns its stdout; stderr goes in the error.
	runCmd = func(name string, args ...string) (string, error) {
		out, err := osexec.Command(name, args...).Output()
		if err != nil {
			var ee *osexec.ExitError
			if errors.As(err, &ee) {
				return string(out), fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(string(ee.Stderr)))
			}
			return string(out), fmt.Errorf("%s: %w", name, err)
		}
		return string(out), nil
	}
	// streamCmd runs a command with the terminal as stdin, stdout and stderr.
	streamCmd = func(name string, args ...string) error {
		cmd := osexec.Command(name, args...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		return cmd.Run()
	}
	sleep = time.Sleep
	now   = time.Now
)

// rejectProd refuses a local prod deploy of a draft-deploy service: prod ships only from CI (tag), with a progressive rollout.
func rejectProd(env EnvConfig, svc service) error {
	if svc.Tool == toolDraftDeploy && env.Stage() == "prod" {
		return fmt.Errorf(
			"%s is deployed with draft-deploy in prod: prod is deployed only by CI (tag), with a progressive rollout; it cannot be deployed from here",
			svc.Name,
		)
	}
	return nil
}

// rejectFunctions refuses deploy:func for a draft-deploy service: the workflow deploys the whole service.
func rejectFunctions(env EnvConfig, svc service) error {
	stage := env.Stage()
	return fmt.Errorf(
		"%s is deployed with draft-deploy: deploying single functions is not available; the %q workflow deploys the whole service. "+
			"Push your branch and run `draft deploy:%s %s`",
		svc.Name, "Manual redeploy (V2)", stage, svc.Name,
	)
}

// preflightBranch checks that the branch the workflow will deploy is the code at hand: the repository is the one the workflow
// belongs to, nothing tracked is uncommitted and the remote branch is at the local HEAD. It returns the branch.
func preflightBranch(dir string) (string, error) {
	remote, err := runCmd("git", "-C", dir, "remote", "get-url", "origin")
	if err != nil {
		return "", fmt.Errorf("reading the origin remote of %s: %w", dir, err)
	}
	if !isWorkflowRepo(remote) {
		return "", fmt.Errorf("origin of %s is %s, not %s: the workflow deploys that repository", dir, strings.TrimSpace(remote), workflowRepo)
	}

	branch, err := runCmd("git", "-C", dir, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return "", fmt.Errorf("reading the current branch: %w", err)
	}
	branch = strings.TrimSpace(branch)
	if branch == "" || branch == "HEAD" {
		return "", fmt.Errorf("HEAD is detached: check out the branch to deploy")
	}

	dirty, err := runCmd("git", "-C", dir, "status", "--porcelain", "--untracked-files=no")
	if err != nil {
		return "", fmt.Errorf("reading the working tree: %w", err)
	}
	if strings.TrimSpace(dirty) != "" {
		return "", fmt.Errorf("the working tree has uncommitted changes: the workflow deploys what is pushed; commit and push them first")
	}

	local, err := runCmd("git", "-C", dir, "rev-parse", "HEAD")
	if err != nil {
		return "", fmt.Errorf("reading HEAD: %w", err)
	}
	local = strings.TrimSpace(local)

	remoteHeads, err := runCmd("git", "-C", dir, "ls-remote", "--heads", "origin", "refs/heads/"+branch)
	if err != nil {
		return "", fmt.Errorf("reading %s on origin: %w", branch, err)
	}
	remoteSHA, _, _ := strings.Cut(strings.TrimSpace(remoteHeads), "\t")
	switch {
	case remoteSHA == "":
		return "", fmt.Errorf("branch %s is not pushed: push it first (git push -u origin %s)", branch, branch)
	case remoteSHA != local:
		return "", fmt.Errorf(
			"HEAD (%s) is not what origin/%s has (%s): there are unpushed commits or the remote moved; push (or pull) first",
			shortSHA(local), branch, shortSHA(remoteSHA),
		)
	}
	return branch, nil
}

func isWorkflowRepo(remote string) bool {
	r := strings.TrimSuffix(strings.TrimSpace(remote), ".git")
	return strings.HasSuffix(r, "github.com/"+workflowRepo) || strings.HasSuffix(r, "github.com:"+workflowRepo)
}

func shortSHA(s string) string {
	if len(s) > 8 {
		return s[:8]
	}
	return s
}

// workflowArgs is the `gh workflow run` command line: stage, the branch as version and the SERVICE_NAME, no groups. safe adds
// deploy_mode=safe; without it the input is not sent and the workflow default (fast) applies.
func workflowArgs(stage, branch, serviceName string, safe bool) []string {
	args := []string{
		"workflow", "run", workflowFile,
		"--repo", workflowRepo,
		"--ref", workflowRef,
		"-f", "stage=" + stage,
		"-f", "version=" + branch,
		"-f", "service=" + serviceName,
	}
	if safe {
		args = append(args, "-f", "deploy_mode=safe")
	}
	return args
}

// runTitle is the run-name of the workflow for these inputs.
func runTitle(stage, serviceName, branch string) string {
	return fmt.Sprintf("Manual redeploy: (%s) %s %s", stage, serviceName, branch)
}

// dispatchWorkflow checks the branch, dispatches the workflow, prints the link to the run and, with Watch, follows it.
func dispatchWorkflow(env EnvConfig, svc service, opts Options) error {
	if err := rejectProd(env, svc); err != nil {
		return err
	}
	serviceName, err := deployServiceName(svc.Dir)
	if err != nil {
		return err
	}
	branch, err := preflightBranch(svc.Dir)
	if err != nil {
		return err
	}

	stage := env.Stage()
	if err := confirmOverwrite(env, serviceName, branch, opts.Yes); err != nil {
		return err
	}
	log.Infof("Dispatching %s (%s) for %s on %s...", workflowFile, workflowRepo, serviceName, branch)
	dispatchedAt := now()
	out, err := runCmd("gh", workflowArgs(stage, branch, serviceName, opts.Safe)...)
	if err != nil {
		return fmt.Errorf("dispatching the workflow: %w", err)
	}

	url, id := findRun(out, stage, serviceName, branch, dispatchedAt)
	if url == "" {
		log.Warnf("Dispatched, but the run link was not found: see https://github.com/%s/actions/workflows/%s", workflowRepo, workflowFile)
		if opts.Watch {
			return errors.New("the dispatched run was not found, so it cannot be watched")
		}
		return nil
	}
	log.Successf("Run: %s", url)

	if !opts.Watch {
		return nil
	}
	if err := streamCmd("gh", "run", "watch", id, "--repo", workflowRepo, "--exit-status"); err != nil {
		code := 1
		var ee *osexec.ExitError
		if errors.As(err, &ee) {
			code = ee.ExitCode()
		}
		return &ExitError{Code: code, Err: fmt.Errorf("run %s did not succeed: %w", url, err)}
	}
	return nil
}

// findRun returns the URL and id of the dispatched run: the one `gh workflow run` printed, else the newest dispatch of the
// workflow that has the run-name of these inputs and started after dispatchedAt.
func findRun(dispatchOutput, stage, serviceName, branch string, dispatchedAt time.Time) (url, id string) {
	if m := runURLPattern.FindStringSubmatch(dispatchOutput); m != nil {
		return m[0], m[1]
	}

	title := runTitle(stage, serviceName, branch)
	for i := range runLookups {
		if i > 0 {
			sleep(runLookupEvery)
		}
		out, err := runCmd("gh", "run", "list", "--repo", workflowRepo, "--workflow", workflowFile,
			"--event", "workflow_dispatch", "--limit", "10", "--json", "databaseId,displayTitle,url,createdAt")
		if err != nil {
			continue
		}
		var runs []struct {
			ID        int64     `json:"databaseId"`
			Title     string    `json:"displayTitle"`
			URL       string    `json:"url"`
			CreatedAt time.Time `json:"createdAt"`
		}
		if json.Unmarshal([]byte(out), &runs) != nil {
			continue
		}
		best := -1
		for j, r := range runs {
			if r.Title == title && !r.CreatedAt.Before(dispatchedAt.Add(-time.Minute)) &&
				(best < 0 || r.CreatedAt.After(runs[best].CreatedAt)) {
				best = j
			}
		}
		if best >= 0 {
			return runs[best].URL, fmt.Sprint(runs[best].ID)
		}
	}
	return "", ""
}
