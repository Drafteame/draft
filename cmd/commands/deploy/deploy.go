package deploy

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Drafteame/draft/cmd/commands/internal/common"
	deployaction "github.com/Drafteame/draft/internal/actions/deploy"
	"github.com/Drafteame/draft/internal/pkg/log"
)

// NewFuncCmd returns a deploy function command for the given environment.
func NewFuncCmd(env deployaction.EnvConfig) *cobra.Command {
	stage := env.Stage()
	var opts deployaction.Options
	cmd := &cobra.Command{
		Use:   fmt.Sprintf("deploy:func:%s <service|path> <function-name> [function-name...]", stage),
		Short: fmt.Sprintf("Deploy one or more Lambda functions to %s", stage),
		Long: fmt.Sprintf(`Package and deploy one or more Lambda functions to %s.

The service argument can be a service name (serverless.yml service: or service.pkl name) or a path.
All functions must belong to the same service; the service is packaged once.

The tool is chosen from deploy.type in the service deploy.yml, for this stage:
  absent, empty or serverless-go  Serverless: sls package, then each zip is uploaded and the
                                  function and its alias are updated.
  draft-deploy                    The "Manual deploy (V3)" workflow of Drafteame/api is dispatched
                                  with these functions (see draft deploy:%s for what that
                                  involves and for the optional flags). draft-deploy deploys one
                                  function at a time and refuses --function for a service with HTTP
                                  API routes. In prod it is refused: prod is deployed only by CI.
  ecs-go                          An error: an ECS service has no functions; deploy the whole
                                  service with draft deploy:%s.
Any other deploy.type is an error.

Examples:
  draft deploy:func:%s gamestats storegamestats
  draft deploy:func:%s gamestats storegamestats otherlambda
  draft deploy:func:%s services/gamestats storegamestats`, stage, stage, stage, stage, stage, stage),
		Args: cobra.MinimumNArgs(2),
		Run: func(c *cobra.Command, args []string) {
			common.ChDir(c)

			if err := deployaction.DeployFunction(env, args[0], args[1:], opts); err != nil {
				var ee *deployaction.ExitError
				if errors.As(err, &ee) {
					log.Exitf(ee.Code, "deploy:func:%s failed: %v", stage, err)
				}
				log.Exitf(1, "deploy:func:%s failed: %v", stage, err)
			}
		},
	}
	addDraftDeployFlags(cmd, &opts, false)
	return cmd
}

// NewServiceCmd returns a deploy service command for the given environment.
func NewServiceCmd(env deployaction.EnvConfig) *cobra.Command {
	stage := env.Stage()
	var opts deployaction.Options
	cmd := &cobra.Command{
		Use:   fmt.Sprintf("deploy:%s <service|path> [service|path...]", stage),
		Short: fmt.Sprintf("Deploy one or more services to %s", stage),
		Long: fmt.Sprintf(`Deploy services to %s without changing directories.

Accepts service names (serverless.yml service:, service.pkl name, or the
SERVICE_NAME of an ecs-go deploy.yml) or paths. Searches the git repository root
to resolve service names. If the same name is declared by several of them,
deploy.yml decides.

The tool is chosen from deploy.type in the service deploy.yml, for this stage
(a string, or a map by stage):
  absent, empty or serverless-go  Serverless (npm run deploy), from this machine.
  draft-deploy                    Not deployed from this machine: the "Manual deploy (V3)"
                                  workflow of Drafteame/api is dispatched (gh workflow run) for
                                  the current branch and the link to the run is printed. The
                                  branch must be pushed and HEAD must be what origin has;
                                  uncommitted or unpushed changes are an error and nothing is
                                  dispatched. The workflow service input is deploy.envs.SERVICE_NAME.
                                  Needs gh, authenticated. In prod it is refused: prod is deployed
                                  only by CI (tag), with a progressive rollout.
                                  Before dispatching it reads, from draft-deploy status (read only),
                                  who has the service live. If it was deployed or rolled back by
                                  someone else (or from another branch) in the last 2 hours it asks
                                  "Overwrite? [y/N]". It does not ask when what runs is from main,
                                  unless it was rolled back in the last 2 hours; an unknown branch
                                  is asked about (never for --dry-run). --yes skips the question.
                                  Generally you do not need any of the optional flags below:
                                  without them service.pkl and the engine defaults apply. A flag
                                  you set is sent to the workflow, which passes it to draft-deploy
                                  for that run only; draft-deploy validates the values.
  ecs-go                          Not deployed from this machine either: the "Manual redeploy (V2)"
                                  workflow of Drafteame/api (deploy_manual_all.yml) is dispatched
                                  for the current branch, with the same branch checks, and only
                                  stage, version and service (deploy.envs.SERVICE_NAME) are sent.
                                  CI builds the image sha-<commit>, writes it to SSM and applies
                                  Terraform. Needs gh, authenticated, and an AWS session of the
                                  stage profile. Refused in prod (only CI deploys it), in a stage
                                  with deploy.skip.<stage>: true, and with any draft-deploy flag
                                  (--dry-run would not stop an ECS deploy); --watch and --yes work.
                                  Before dispatching it reads, for every ECS service of
                                  deploy.matrix.SERVICE, the image in SSM (/ecs/<stage>/<name>/image)
                                  and its sha-<commit> tag in ECR (read only). If that image was
                                  deployed in the last 2 hours and its commit is neither on main
                                  nor in the branch being deployed, it asks "Overwrite? [y/N]",
                                  naming the commit and its pull request. If it cannot be read it
                                  warns and asks anyway. --yes skips the question.
Any other value is an error and nothing is deployed.

Examples:
  draft deploy:%s gamestats
  draft deploy:%s gamestats notification-engine-v2 usertracking
  draft deploy:%s services/gamestats
  draft deploy:%s gamestats services/other-service`, stage, stage, stage, stage, stage),
		Args: cobra.MinimumNArgs(1),
		Run: func(c *cobra.Command, args []string) {
			common.ChDir(c)

			if len(opts.Params.Functions) > 0 && len(args) > 1 {
				log.Exitf(1, "deploy:%s failed: --functions needs exactly one service, got %d", stage, len(args))
			}

			results := deployaction.DeployService(env, args, opts)

			hasError := false
			if len(results) > 1 {
				log.Info("\n─── Deploy Summary ───")
			}
			for _, r := range results {
				if r.Err != nil {
					log.Errorf("✗ %s: %v", r.Name, r.Err)
					hasError = true
				} else {
					log.Successf("✓ %s", r.Name)
				}
			}

			if hasError {
				log.Exitf(exitCode(results), "one or more deploys failed")
			}
		},
	}
	addDraftDeployFlags(cmd, &opts, true)
	return cmd
}

// addDraftDeployFlags adds the flags of a workflow dispatch. --watch and --yes apply to draft-deploy and ecs-go services; the
// others only to draft-deploy services (a Serverless or ECS service is an error when one is set). Generally none of them is
// needed: unset, the service's own values apply. withFunctions adds --functions, which deploy:func gets from its arguments
// instead.
func addDraftDeployFlags(cmd *cobra.Command, opts *deployaction.Options, withFunctions bool) {
	f := cmd.Flags()
	p := &opts.Params

	f.BoolVar(&opts.Watch, "watch", false,
		"Follow the dispatched workflow run until it ends and exit with its code (draft-deploy and ecs-go services)")
	f.BoolVarP(&opts.Yes, "yes", "y", false,
		"Do not ask before replacing a recent deploy of someone else's code, or a recent rollback (draft-deploy and ecs-go services; see the help)")

	const generally = "Generally leave unset (service.pkl decides). "
	if withFunctions {
		f.StringSliceVar(&p.Functions, "functions", nil, generally+"Only these functions, comma-separated; unset deploys the whole service (draft-deploy services only)")
	}
	f.StringVar(&p.Strategy, "strategy", "", generally+"Rollout strategy: direct or gradual; prod does not accept direct (draft-deploy services only)")
	f.StringVar(&p.Steps, "steps", "", generally+"Rollout percentages, comma-separated, e.g. 5,20,50,75; 100% is added at the end (draft-deploy services only)")
	f.StringVar(&p.StepSeconds, "step-seconds", "", generally+"Seconds to wait after each rollout step (draft-deploy services only)")
	f.StringVar(&p.BakeSeconds, "bake-seconds", "", generally+"Seconds to observe after reaching 100% (draft-deploy services only)")
	f.StringVar(&p.WatchSeconds, "watch-seconds", "", generally+"Seconds to watch after 100% of a direct release (draft-deploy services only)")
	f.StringVar(&p.ErrorThreshold, "error-threshold", "", generally+"Maximum error rate of the new version before a rollback, e.g. 0.05 (draft-deploy services only)")
	f.StringVar(&p.MinInvocations, "min-invocations", "", generally+"Invocations below which the old version counts as low traffic (draft-deploy services only)")
	f.StringVar(&p.EvaluationSeconds, "evaluation-seconds", "", generally+"CloudWatch evaluation window in seconds (draft-deploy services only)")
	f.StringVar(&p.MetricsDelaySeconds, "metrics-delay-seconds", "", generally+"CloudWatch metrics delay in seconds (draft-deploy services only)")
	f.StringVar(&p.TrafficLookbackSeconds, "traffic-lookback-seconds", "", generally+"Lookback in seconds to classify the traffic of the old version (draft-deploy services only)")
	f.StringVar(&p.Concurrency, "concurrency", "", generally+"Functions built and released at once, 1 to 25 (draft-deploy services only)")
	f.StringVar(&p.KeepVersions, "keep-versions", "", generally+"Recent versions kept per function; 0 disables pruning (draft-deploy services only)")
	f.StringVar(&p.WaitBusy, "wait-busy", "", generally+"How long to wait for another deploy of the service: 90s, 15m, 1h or off (draft-deploy services only)")
	f.StringVar(&p.Reason, "reason", "", generally+"Reason recorded for the draft-deploy flags that ask for one (draft-deploy services only)")
	f.BoolVar(&p.AllowOlder, "allow-older", false, "Generally leave off. Deploy this commit even if a newer one is already live (draft-deploy services only)")
	f.BoolVar(&opts.Safe, "safe", false,
		"Generally leave off. In dev, watch CloudWatch for 60 s after 100% and roll back on an error (draft-deploy services only)")
	f.BoolVar(&p.DryRun, "dry-run", false, "Only print the resolved function config in the workflow run, deploy nothing (draft-deploy services only)")
}

// exitCode is the code of the first failed deploy that carries one (a watched run), else 1.
func exitCode(results []deployaction.DeployResult) int {
	for _, r := range results {
		var ee *deployaction.ExitError
		if errors.As(r.Err, &ee) {
			return ee.Code
		}
	}
	return 1
}
