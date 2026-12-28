package deploy

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/Drafteame/draft/internal/pkg/log"
)

// Services that run on ECS (deploy.type ecs-go) are built and deployed by CI with backend-ci's ecs-go preset: it pushes the
// image `sha-<commit>` to ECR, writes it to SSM and dispatches a Terraform apply. `draft` dispatches "Manual redeploy (V2)" of
// the api repository for the current branch, the manual workflow that deploys them ("Manual deploy (V3)" only takes
// draft-deploy services).
const (
	ecsWorkflow = "deploy_manual_all.yml"
	dockerfile  = "Dockerfile"
)

// ecsCommitTag is the immutable tag backend-ci gives every image: sha-<full commit>.
var ecsCommitTag = regexp.MustCompile(`^sha-([0-9a-f]{40})$`)

// ecsPlan is what the deploy.yml of an ECS service says for a stage.
type ecsPlan struct {
	ServiceName string      // deploy.envs.SERVICE_NAME: the workflow selects the service by it
	Skipped     bool        // deploy.skip.<stage> is true: discovery leaves the service out
	Targets     []ecsTarget // deploy.matrix.SERVICE, with $STAGE replaced
}

// ecsTarget is one ECS service that runs the image.
type ecsTarget struct {
	Cluster string
	Name    string
}

// readECSPlan reads the deploy.yml of the ECS service in dir for stage.
func readECSPlan(dir, stage string) (ecsPlan, error) {
	serviceName, err := deployServiceName(dir)
	if err != nil {
		return ecsPlan{}, err
	}

	path := filepath.Join(dir, deployFile)
	content, err := os.ReadFile(path)
	if err != nil {
		return ecsPlan{}, fmt.Errorf("reading %s: %w", path, err)
	}
	var doc struct {
		Deploy struct {
			Skip   map[string]any `yaml:"skip"`
			Matrix struct {
				Service []struct {
					Cluster string `yaml:"cluster"`
					Name    string `yaml:"name"`
				} `yaml:"SERVICE"`
			} `yaml:"matrix"`
		} `yaml:"deploy"`
	}
	if err := yaml.Unmarshal(content, &doc); err != nil {
		return ecsPlan{}, fmt.Errorf("parsing %s: %w", path, err)
	}

	// Same test as backend-ci's discovery: `.deploy.skip.<stage> // false` is "true".
	plan := ecsPlan{ServiceName: serviceName, Skipped: fmt.Sprint(doc.Deploy.Skip[stage]) == "true"}
	for _, s := range doc.Deploy.Matrix.Service {
		t := ecsTarget{Cluster: expandStage(s.Cluster, stage), Name: expandStage(s.Name, stage)}
		if t.Name == "" {
			return ecsPlan{}, fmt.Errorf("%s: every deploy.matrix.SERVICE entry needs a name", path)
		}
		plan.Targets = append(plan.Targets, t)
	}
	if len(plan.Targets) == 0 {
		return ecsPlan{}, fmt.Errorf("%s has no deploy.matrix.SERVICE: the ecs-go preset deploys to the ECS services listed there", path)
	}
	return plan, nil
}

func expandStage(s, stage string) string {
	return strings.NewReplacer("${STAGE}", stage, "$STAGE", stage).Replace(strings.TrimSpace(s))
}

// imageParameter is the SSM parameter backend-ci writes the image of an ECS service to (scripts/bash/ecs_deploy.sh): the ECS
// name without its -<stage> suffix, under /ecs/<stage>.
func imageParameter(stage, ecsName string) string {
	return "/ecs/" + stage + "/" + strings.TrimSuffix(ecsName, "-"+stage) + "/image"
}

// ecsWorkflowArgs is the `gh workflow run` command line of "Manual redeploy (V2)" for one service: only stage, the branch as
// version and the SERVICE_NAME. cli_dry_run is not sent: it only reaches draft-deploy, and an ECS deploy would run anyway.
func ecsWorkflowArgs(stage, branch, serviceName string) []string {
	return dispatchArgs(ecsWorkflow, []string{"stage=" + stage, "version=" + branch, "service=" + serviceName})
}

// ecsRunTitle is the run-name of "Manual redeploy (V2)" for one service.
func ecsRunTitle(stage, serviceName, branch string) string {
	return fmt.Sprintf("Manual redeploy: (%s) %s %s", stage, serviceName, branch)
}

// deployECSService checks the service and the branch, asks before replacing a recent deploy of other code, dispatches
// "Manual redeploy (V2)", prints the link to the run and, with Watch, follows it.
func deployECSService(env EnvConfig, svc service, opts Options) error {
	if err := rejectProd(env, svc); err != nil {
		return err
	}
	if flags := opts.draftDeployFlags(); len(flags) > 0 {
		return fmt.Errorf("%s apply only to draft-deploy services: %s is deployed to ECS (%s)", strings.Join(flags, ", "), svc.Name, typeECSGo)
	}

	skip, err := validateServiceDir(svc)
	if err != nil {
		return err
	}
	if skip {
		log.Warnf("Skipping %s: .deployignore found", svc.Dir)
		return nil
	}

	stage := env.Stage()
	plan, err := readECSPlan(svc.Dir, stage)
	if err != nil {
		return err
	}
	// The workflow would succeed without deploying anything: say so before dispatching.
	if plan.Skipped {
		return fmt.Errorf("%s is not deployed to %s (deploy.skip.%s in %s): nothing to deploy",
			plan.ServiceName, stage, stage, filepath.Join(svc.Dir, deployFile))
	}

	branch, head, err := preflightBranch(svc.Dir)
	if err != nil {
		return err
	}
	if err := confirmECSOverwrite(env, plan, branch, head, opts.Yes); err != nil {
		return err
	}

	log.Infof("Dispatching %s (%s) for %s on %s...", ecsWorkflow, workflowRepo, plan.ServiceName, branch)
	return runWorkflow(ecsWorkflowArgs(stage, branch, plan.ServiceName), ecsWorkflow,
		ecsRunTitle(stage, plan.ServiceName, branch), opts.Watch)
}

// confirmECSOverwrite asks before a dispatch would replace, in some ECS service of the matrix, an image deployed in the last two
// hours whose commit is neither on main nor in the branch being deployed: someone else is probably using it. yes skips the
// check. When what runs cannot be read it warns and asks anyway.
func confirmECSOverwrite(env EnvConfig, plan ecsPlan, branch, head string, yesFlag bool) error {
	if yesFlag {
		return nil
	}
	stage := env.Stage()

	var running []string
	for _, t := range plan.Targets {
		msg, err := foreignRecentImage(env, t, branch, head)
		if err != nil {
			log.Warnf("Could not read what %s runs in %s: %v", t.Name, stage, err)
			return decline(ask(fmt.Sprintf("Could not read what %s runs in %s. Overwrite? [y/N]", t.Name, stage)))
		}
		if msg != "" {
			running = append(running, msg)
		}
	}
	if len(running) == 0 {
		return nil
	}
	return decline(ask(strings.Join(running, "; ") + ". Overwrite? [y/N]"))
}

// foreignRecentImage describes the image the ECS service t runs when it was deployed in the last two hours and its commit is
// neither on main nor in the branch at head; otherwise (or when nothing was deployed yet) it returns "".
func foreignRecentImage(env EnvConfig, t ecsTarget, branch, head string) (string, error) {
	stage := env.Stage()
	param := imageParameter(stage, t.Name)
	out, err := runCmd("aws", "ssm", "get-parameter", "--name", param,
		"--profile", env.Profile, "--region", deployRegion, "--output", "json")
	if err != nil {
		if strings.Contains(err.Error(), "ParameterNotFound") {
			return "", nil
		}
		return "", fmt.Errorf("reading %s: %w", param, err)
	}
	var got struct {
		Parameter struct {
			Value            string `json:"Value"`
			LastModifiedDate any    `json:"LastModifiedDate"`
		} `json:"Parameter"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		return "", fmt.Errorf("reading %s: %w", param, err)
	}
	deployedAt, ok := awsTime(got.Parameter.LastModifiedDate)
	if !ok {
		return "", fmt.Errorf("%s has no readable LastModifiedDate", param)
	}
	if now().Sub(deployedAt) > recentWindow {
		return "", nil
	}

	repo, digest, ok := splitImage(got.Parameter.Value)
	if !ok {
		return "", fmt.Errorf("%s holds %q, not <registry>/<repository>@<digest>", param, got.Parameter.Value)
	}
	commit, err := imageCommit(env, repo, digest)
	if err != nil {
		return "", err
	}

	what := "an image without a commit tag (" + shortDigest(digest) + ")"
	if commit != "" {
		if commit == head || containsCommit(commit, "main") || containsCommit(commit, head) {
			return "", nil
		}
		what = "commit " + shortSHA(commit)
		if url, author, ok := pullRequestOf(commit); ok {
			what += fmt.Sprintf(" (%s by %s)", url, author)
		}
		what += ", which is neither on main nor in " + branch
	}
	return fmt.Sprintf("%s in %s is running %s, deployed %d min ago", t.Name, stage, what, minutesAgo(deployedAt)), nil
}

// imageCommit returns the commit of the sha-<commit> tag of the image, or "" when it has none.
func imageCommit(env EnvConfig, repo, digest string) (string, error) {
	out, err := runCmd("aws", "ecr", "describe-images", "--repository-name", repo, "--image-ids", "imageDigest="+digest,
		"--profile", env.Profile, "--region", deployRegion, "--query", "imageDetails[0].imageTags", "--output", "json")
	if err != nil {
		return "", fmt.Errorf("reading the tags of %s@%s: %w", repo, shortDigest(digest), err)
	}
	var tags []string
	if err := json.Unmarshal([]byte(out), &tags); err != nil {
		return "", fmt.Errorf("reading the tags of %s@%s: %w", repo, shortDigest(digest), err)
	}
	for _, tag := range tags {
		if m := ecsCommitTag.FindStringSubmatch(tag); m != nil {
			return m[1], nil
		}
	}
	return "", nil
}

// containsCommit tells whether ref (a branch or a commit of the api repository on GitHub) contains commit. Any failure is false:
// the question is asked.
func containsCommit(commit, ref string) bool {
	out, err := runCmd("gh", "api", fmt.Sprintf("repos/%s/compare/%s...%s", workflowRepo, commit, ref), "--jq", ".status")
	if err != nil {
		return false
	}
	status := strings.TrimSpace(out)
	return status == "ahead" || status == "identical"
}

// splitImage splits <registry>/<repository>@<digest>.
func splitImage(image string) (repo, digest string, ok bool) {
	ref, digest, found := strings.Cut(strings.TrimSpace(image), "@")
	if !found || digest == "" {
		return "", "", false
	}
	repo = ref[strings.LastIndex(ref, "/")+1:]
	return repo, digest, repo != ""
}

func shortDigest(digest string) string {
	_, hex, _ := strings.Cut(digest, ":")
	if len(hex) > 12 {
		hex = hex[:12]
	}
	return hex
}

// awsTime reads a timestamp of the AWS CLI JSON output: ISO 8601 by default, epoch seconds with cli_timestamp_format = none.
func awsTime(v any) (time.Time, bool) {
	switch t := v.(type) {
	case string:
		if parsed, err := time.Parse(time.RFC3339, t); err == nil {
			return parsed, true
		}
		if secs, err := strconv.ParseFloat(t, 64); err == nil {
			return time.Unix(0, int64(secs*float64(time.Second))), true
		}
	case float64:
		return time.Unix(0, int64(t*float64(time.Second))), true
	}
	return time.Time{}, false
}
