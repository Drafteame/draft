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
// lease, and a takeover asks GitHub whether that run is still alive). `draft` dispatches a manual deploy workflow of the api
// repository for the current branch instead ("Manual deploy (V3)"; ECS services use "Manual redeploy (V2)", see ecs.go).
const (
	workflowRepo        = "Drafteame/api"
	draftDeployWorkflow = "deploy_manual_v3.yml"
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
	// Safe dispatches the workflow with safe_deploy=true: dev watches CloudWatch for 60 s after 100% and rolls back on an error.
	Safe bool
	// Yes skips the question asked before replacing a version someone else deployed recently.
	Yes bool
	// Params are the optional draft-deploy parameters of the workflow. Empty means "what service.pkl says": nothing is sent.
	Params DeployParams
}

// DeployParams are the inputs of the "Manual deploy (V3)" workflow that tune a draft-deploy deploy. Generally none is needed: an
// empty value is not sent and the service's own value (service.pkl, engine defaults) applies. The values are strings as typed;
// draft-deploy validates them.
type DeployParams struct {
	// Functions limits the deploy to these functions; empty deploys the whole service.
	Functions []string

	Strategy               string
	Steps                  string
	StepSeconds            string
	BakeSeconds            string
	WatchSeconds           string
	ErrorThreshold         string
	MinInvocations         string
	EvaluationSeconds      string
	MetricsDelaySeconds    string
	TrafficLookbackSeconds string
	Concurrency            string
	KeepVersions           string
	WaitBusy               string
	Reason                 string

	AllowOlder bool
	DryRun     bool
}

// input is one workflow input and the flag it comes from.
type input struct{ name, flag, value string }

// inputs lists the parameters that are set, in the order the workflow declares them. Empty values are left out.
func (p DeployParams) inputs() []input {
	all := []input{
		{"functions", "--functions", strings.Join(p.Functions, ",")},
		{"strategy", "--strategy", p.Strategy},
		{"steps", "--steps", p.Steps},
		{"step_seconds", "--step-seconds", p.StepSeconds},
		{"bake_seconds", "--bake-seconds", p.BakeSeconds},
		{"watch_seconds", "--watch-seconds", p.WatchSeconds},
		{"error_threshold", "--error-threshold", p.ErrorThreshold},
		{"min_invocations", "--min-invocations", p.MinInvocations},
		{"evaluation_seconds", "--evaluation-seconds", p.EvaluationSeconds},
		{"metrics_delay_seconds", "--metrics-delay-seconds", p.MetricsDelaySeconds},
		{"traffic_lookback_seconds", "--traffic-lookback-seconds", p.TrafficLookbackSeconds},
		{"concurrency", "--concurrency", p.Concurrency},
		{"keep_versions", "--keep-versions", p.KeepVersions},
		{"wait_busy", "--wait-busy", p.WaitBusy},
		{"reason", "--reason", p.Reason},
	}
	if p.AllowOlder {
		all = append(all, input{"allow_older", "--allow-older", "true"})
	}
	if p.DryRun {
		all = append(all, input{"dry_run", "--dry-run", "true"})
	}

	set := all[:0:0]
	for _, in := range all {
		if v := strings.TrimSpace(in.value); v != "" {
			in.value = v
			set = append(set, in)
		}
	}
	return set
}

// draftDeployFlags lists the flags that only mean something for a draft-deploy service and were given (including --safe).
func (o Options) draftDeployFlags() []string {
	var flags []string
	for _, in := range o.Params.inputs() {
		flags = append(flags, in.flag)
	}
	if o.Safe {
		flags = append(flags, "--safe")
	}
	return flags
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

// rejectProd refuses a local prod deploy of a draft-deploy or an ECS service: prod ships only from CI (tag), a draft-deploy
// service with a progressive rollout.
func rejectProd(env EnvConfig, svc service) error {
	if env.Stage() != "prod" {
		return nil
	}
	switch svc.Tool {
	case toolDraftDeploy:
		return fmt.Errorf(
			"%s is deployed with draft-deploy in prod: prod is deployed only by CI (tag), with a progressive rollout; it cannot be deployed from here",
			svc.Name,
		)
	case toolECS:
		return fmt.Errorf("%s is deployed to ECS (%s): prod is deployed only by CI (tag); it cannot be deployed from here", svc.Name, typeECSGo)
	default:
		return nil
	}
}

// preflightBranch checks that the branch the workflow will deploy is the code at hand: the repository is the one the workflow
// belongs to, nothing tracked is uncommitted and the remote branch is at the local HEAD. It returns the branch and its commit.
func preflightBranch(dir string) (branch, head string, err error) {
	remote, err := runCmd("git", "-C", dir, "remote", "get-url", "origin")
	if err != nil {
		return "", "", fmt.Errorf("reading the origin remote of %s: %w", dir, err)
	}
	if !isWorkflowRepo(remote) {
		return "", "", fmt.Errorf("origin of %s is %s, not %s: the workflow deploys that repository", dir, strings.TrimSpace(remote), workflowRepo)
	}

	branch, err = runCmd("git", "-C", dir, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return "", "", fmt.Errorf("reading the current branch: %w", err)
	}
	branch = strings.TrimSpace(branch)
	if branch == "" || branch == "HEAD" {
		return "", "", fmt.Errorf("HEAD is detached: check out the branch to deploy")
	}

	dirty, err := runCmd("git", "-C", dir, "status", "--porcelain", "--untracked-files=no")
	if err != nil {
		return "", "", fmt.Errorf("reading the working tree: %w", err)
	}
	if strings.TrimSpace(dirty) != "" {
		return "", "", fmt.Errorf("the working tree has uncommitted changes: the workflow deploys what is pushed; commit and push them first")
	}

	local, err := runCmd("git", "-C", dir, "rev-parse", "HEAD")
	if err != nil {
		return "", "", fmt.Errorf("reading HEAD: %w", err)
	}
	local = strings.TrimSpace(local)

	remoteHeads, err := runCmd("git", "-C", dir, "ls-remote", "--heads", "origin", "refs/heads/"+branch)
	if err != nil {
		return "", "", fmt.Errorf("reading %s on origin: %w", branch, err)
	}
	remoteSHA, _, _ := strings.Cut(strings.TrimSpace(remoteHeads), "\t")
	switch {
	case remoteSHA == "":
		return "", "", fmt.Errorf("branch %s is not pushed: push it first (git push -u origin %s)", branch, branch)
	case remoteSHA != local:
		return "", "", fmt.Errorf(
			"HEAD (%s) is not what origin/%s has (%s): there are unpushed commits or the remote moved; push (or pull) first",
			shortSHA(local), branch, shortSHA(remoteSHA),
		)
	}
	return branch, local, nil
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

// dispatchArgs is the `gh workflow run` command line of a workflow of the api repository with these name=value inputs.
func dispatchArgs(file string, inputs []string) []string {
	args := []string{"workflow", "run", file, "--repo", workflowRepo, "--ref", workflowRef}
	for _, in := range inputs {
		args = append(args, "-f", in)
	}
	return args
}

// workflowArgs is the `gh workflow run` command line of "Manual deploy (V3)": stage, the branch as version, the SERVICE_NAME and
// only the parameters that are set. safe adds safe_deploy=true; without it, and without the optional parameters, the workflow
// defaults apply.
func workflowArgs(stage, branch, serviceName string, opts Options) []string {
	inputs := []string{"stage=" + stage, "version=" + branch, "service=" + serviceName}
	for _, in := range opts.Params.inputs() {
		inputs = append(inputs, in.name+"="+in.value)
	}
	if opts.Safe {
		inputs = append(inputs, "safe_deploy=true")
	}
	return dispatchArgs(draftDeployWorkflow, inputs)
}

// runTitle is the run-name of "Manual deploy (V3)" for these inputs.
func runTitle(stage, serviceName, branch string, p DeployParams) string {
	title := fmt.Sprintf("Manual deploy V3: (%s) %s %s", stage, serviceName, branch)
	if fns := strings.TrimSpace(strings.Join(p.Functions, ",")); fns != "" {
		title += " [" + fns + "]"
	}
	if p.DryRun {
		title += " (dry run)"
	}
	return title
}

// dispatchWorkflow checks the branch, dispatches "Manual deploy (V3)", prints the link to the run and, with Watch, follows it.
func dispatchWorkflow(env EnvConfig, svc service, opts Options) error {
	if err := rejectProd(env, svc); err != nil {
		return err
	}
	serviceName, err := deployServiceName(svc.Dir)
	if err != nil {
		return err
	}
	branch, _, err := preflightBranch(svc.Dir)
	if err != nil {
		return err
	}

	stage := env.Stage()
	// A dry run replaces nothing, so there is nothing to ask about.
	if !opts.Params.DryRun {
		if err := confirmOverwrite(env, serviceName, branch, opts.Yes); err != nil {
			return err
		}
	}
	log.Infof("Dispatching %s (%s) for %s on %s...", draftDeployWorkflow, workflowRepo, serviceName, branch)
	return runWorkflow(workflowArgs(stage, branch, serviceName, opts), draftDeployWorkflow,
		runTitle(stage, serviceName, branch, opts.Params), opts.Watch)
}

// runWorkflow runs the `gh workflow run` command line args of file, prints the link to the run (the one gh printed, else the one
// whose run-name is title) and, with watch, follows it and ends with its exit code.
func runWorkflow(args []string, file, title string, watch bool) error {
	dispatchedAt := now()
	out, err := runCmd("gh", args...)
	if err != nil {
		return fmt.Errorf("dispatching the workflow: %w", err)
	}

	url, id := findRun(out, file, title, dispatchedAt)
	if url == "" {
		log.Warnf("Dispatched, but the run link was not found: see https://github.com/%s/actions/workflows/%s", workflowRepo, file)
		if watch {
			return errors.New("the dispatched run was not found, so it cannot be watched")
		}
		return nil
	}
	log.Successf("Run: %s", url)

	if !watch {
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
// workflow file whose run-name is title and that started after dispatchedAt.
func findRun(dispatchOutput, file, title string, dispatchedAt time.Time) (url, id string) {
	if m := runURLPattern.FindStringSubmatch(dispatchOutput); m != nil {
		return m[0], m[1]
	}

	for i := range runLookups {
		if i > 0 {
			sleep(runLookupEvery)
		}
		out, err := runCmd("gh", "run", "list", "--repo", workflowRepo, "--workflow", file,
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
