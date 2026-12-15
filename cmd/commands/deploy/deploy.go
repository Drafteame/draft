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
	return &cobra.Command{
		Use:   fmt.Sprintf("deploy:func:%s <service|path> <function-name> [function-name...]", stage),
		Short: fmt.Sprintf("Deploy one or more Lambda functions to %s", stage),
		Long: fmt.Sprintf(`Package and deploy one or more Lambda functions to %s.

The service argument can be a service name (serverless.yml service: or service.pkl name) or a path.
All functions must belong to the same service; the service is packaged once.

Only Serverless services (deploy.type absent, empty or serverless-go in the service deploy.yml,
for this stage) can be deployed function by function. A draft-deploy service is refused: its
workflow deploys the whole service; use draft deploy:%s instead. Any other deploy.type is an error.

Examples:
  draft deploy:func:%s gamestats storegamestats
  draft deploy:func:%s gamestats storegamestats otherlambda
  draft deploy:func:%s services/gamestats storegamestats`, stage, stage, stage, stage, stage),
		Args: cobra.MinimumNArgs(2),
		Run: func(c *cobra.Command, args []string) {
			common.ChDir(c)

			if err := deployaction.DeployFunction(env, args[0], args[1:]); err != nil {
				log.Exitf(1, "deploy:func:%s failed: %v", stage, err)
			}
		},
	}
}

// NewServiceCmd returns a deploy service command for the given environment.
func NewServiceCmd(env deployaction.EnvConfig) *cobra.Command {
	stage := env.Stage()
	var opts deployaction.Options
	cmd := &cobra.Command{
		Use:   fmt.Sprintf("deploy:%s <service|path> [service|path...]", stage),
		Short: fmt.Sprintf("Deploy one or more services to %s", stage),
		Long: fmt.Sprintf(`Deploy services to %s without changing directories.

Accepts service names (serverless.yml service: or service.pkl name) or paths.
Searches the git repository root to resolve service names. If the same name is
declared by both a serverless.yml and a service.pkl, deploy.yml decides.

The tool is chosen from deploy.type in the service deploy.yml, for this stage
(a string, or a map by stage):
  absent, empty or serverless-go  Serverless (npm run deploy), from this machine.
  draft-deploy                    Not deployed from this machine: the "Manual redeploy (V2)"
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
                                  is asked about. --yes skips the question. --safe dispatches with
                                  deploy_mode=safe (dev watches CloudWatch 60 s after 100%% and rolls back on an error).
Any other value is an error and nothing is deployed.

Examples:
  draft deploy:%s gamestats
  draft deploy:%s gamestats notification-engine-v2 usertracking
  draft deploy:%s services/gamestats
  draft deploy:%s gamestats services/other-service`, stage, stage, stage, stage, stage),
		Args: cobra.MinimumNArgs(1),
		Run: func(c *cobra.Command, args []string) {
			common.ChDir(c)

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
	cmd.Flags().BoolVar(&opts.Watch, "watch", false,
		"Follow the dispatched workflow run until it ends and exit with its code (draft-deploy services only)")
	cmd.Flags().BoolVar(&opts.Safe, "safe", false,
		"Dispatch with deploy_mode=safe: dev watches CloudWatch for 60 s after 100% and rolls back on an error (draft-deploy services only)")
	cmd.Flags().BoolVarP(&opts.Yes, "yes", "y", false,
		"Do not ask before replacing a version someone else deployed (not from main) or that was rolled back in the last 2 hours (draft-deploy services only)")
	return cmd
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
