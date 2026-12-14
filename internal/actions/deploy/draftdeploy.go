package deploy

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	osexec "os/exec"
	"os/user"
	"regexp"
	"strings"
	"time"

	"github.com/Drafteame/draft/internal/pkg/exec"
	"github.com/Drafteame/draft/internal/pkg/log"
)

const (
	draftDeployBin = "draft-deploy"

	defaultStateTable = "draft_deploy_state"
	envStateTable     = "DRAFT_DEPLOY_STATE_TABLE"
	envPackageBucket  = "DRAFT_DEPLOY_PACKAGE_BUCKET"

	maxRequestIDLen = 120
	requestIDHash   = 8

	rolloutDirect  = "direct"
	rolloutGradual = "gradual"
)

// Options are the per-invocation settings of a deploy command.
type Options struct {
	// Rollout is passed as-is to draft-deploy (--rollout). Empty keeps its default.
	// It has no effect on Serverless services.
	Rollout string
}

// Validate checks the options.
func (o Options) Validate() error {
	switch o.Rollout {
	case "", rolloutDirect, rolloutGradual:
		return nil
	default:
		return fmt.Errorf("invalid --rollout %q (use %s or %s)", o.Rollout, rolloutDirect, rolloutGradual)
	}
}

// Seams replaced in tests: nothing here may run the real draft-deploy there.
var (
	lookPath       = osexec.LookPath
	runDraftDeploy = func(args []string) error {
		cmd := osexec.Command(draftDeployBin, args...)
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		return cmd.Run()
	}
	now         = time.Now
	currentUser = func() string {
		if u, err := user.Current(); err == nil && u.Username != "" {
			return u.Username
		}
		return os.Getenv("USER")
	}
	gitShortSHA = func(dir string) string {
		out, err := exec.Command(fmt.Sprintf("git -C %q rev-parse --short HEAD", dir))
		if err != nil {
			return ""
		}
		return strings.TrimSpace(out)
	}
)

// rejectProd refuses a local prod deploy of a draft-deploy service: prod ships
// only from CI (tag) with a progressive rollout.
func rejectProd(env EnvConfig, svc service) error {
	if svc.Tool == toolDraftDeploy && env.Stage() == "prod" {
		return fmt.Errorf(
			"%s is deployed with draft-deploy in prod: prod is deployed only by CI (tag), with a progressive rollout; local prod deploys are not allowed",
			svc.Name,
		)
	}
	return nil
}

// recoveryStore resolves the state table and the package bucket of a stage, as
// CI does: dev and prod have a default bucket, any other stage (feature) needs
// DRAFT_DEPLOY_PACKAGE_BUCKET. Without both, draft-deploy runs without its
// recovery ledger, so they are always passed.
func recoveryStore(stage string, getenv func(string) string) (table, bucket string, err error) {
	bucket = getenv(envPackageBucket)
	if bucket == "" {
		switch stage {
		case "dev", "prod":
			bucket = "draft-deploy-packages-" + stage
		default:
			return "", "", fmt.Errorf("no package bucket for stage %q: set %s", stage, envPackageBucket)
		}
	}
	table = getenv(envStateTable)
	if table == "" {
		table = defaultStateTable
	}
	return table, bucket, nil
}

var invalidRequestIDChars = regexp.MustCompile(`[^A-Za-z0-9._-]`)

// sanitizeRequestID replaces characters outside [A-Za-z0-9._-] with "-". Over
// 120 chars it keeps 111 and appends a short hash of the original so distinct
// inputs stay distinct (same rule as recovery_request_id in backend-ci).
func sanitizeRequestID(raw string) string {
	id := invalidRequestIDChars.ReplaceAllString(raw, "-")
	if len(id) > maxRequestIDLen {
		sum := sha256.Sum256([]byte(raw))
		id = id[:maxRequestIDLen-requestIDHash-1] + "-" + hex.EncodeToString(sum[:])[:requestIDHash]
	}
	return id
}

// newRequestID builds the id of one local deploy attempt:
// local-<user>-<service>-<stage>-<shortsha>-<timestamp>. The timestamp makes it
// unique per attempt: a local deploy must not resume another one.
func newRequestID(userName, serviceName, stage, sha string, t time.Time) string {
	if userName == "" {
		userName = "unknown"
	}
	if sha == "" {
		sha = "nogit"
	}
	raw := fmt.Sprintf("local-%s-%s-%s-%s-%s", userName, serviceName, stage, sha, t.UTC().Format("20060102T150405Z"))
	return sanitizeRequestID(raw)
}

// draftDeployArgs builds the draft-deploy command line. function is empty to
// deploy the whole service.
func draftDeployArgs(env EnvConfig, dir, bucket, table, requestID, rollout, function string) []string {
	args := []string{
		"deploy",
		"--service-dir", dir,
		"--stage", env.Stage(),
		"--profile", env.Profile,
		"--source", "local",
		"--state-table", table,
		"--package-bucket", bucket,
		"--request-id", requestID,
	}
	if rollout != "" {
		args = append(args, "--rollout", rollout)
	}
	if function != "" {
		args = append(args, "--function", function)
	}
	return args
}

// deployWithDraftDeploy deploys svc with draft-deploy: the whole service when
// functions is empty, otherwise one draft-deploy run per function, in series (the
// lease is per service). Output of draft-deploy, errors included, goes to the
// terminal untouched. Returns one error slot per run (one for a whole service).
func deployWithDraftDeploy(env EnvConfig, svc service, functions []string, opts Options) []error {
	stage := env.Stage()

	if _, err := lookPath(draftDeployBin); err != nil {
		return []error{fmt.Errorf(
			"%s not found in PATH: it comes with the devenv of the api repo (run inside `devenv shell`) or install it from Drafteame/draft-deploy",
			draftDeployBin,
		)}
	}

	table, bucket, err := recoveryStore(stage, os.Getenv)
	if err != nil {
		return []error{err}
	}

	runs := functions
	if len(runs) == 0 {
		runs = []string{""}
	}

	sha := gitShortSHA(svc.Dir)
	errs := make([]error, len(runs))
	for i, fn := range runs {
		// One id per attempt, so a failed function is never resumed by the next.
		name := svc.Name
		if fn != "" {
			name += "-" + fn
		}
		id := newRequestID(currentUser(), name, stage, sha, now())
		args := draftDeployArgs(env, svc.Dir, bucket, table, id, opts.Rollout, fn)
		log.Infof("Running: %s %s", draftDeployBin, strings.Join(args, " "))
		if err := runDraftDeploy(args); err != nil {
			errs[i] = fmt.Errorf("draft-deploy failed: %w", err)
		}
	}
	return errs
}
