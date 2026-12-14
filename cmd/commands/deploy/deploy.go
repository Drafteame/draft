package deploy

import (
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
		Long: fmt.Sprintf(`Deploy one or more Lambda functions to %s.

The service argument can be a service name (serverless.yml service: or service.pkl name) or a path.
All functions must belong to the same service.

The tool is chosen from deploy.type in the service deploy.yml, for this stage:
  absent, empty or serverless-go  Serverless: the service is packaged once with sls,
                                  then each function code is updated and its alias moved.
  draft-deploy                    draft-deploy deploy --function <name>, once per function, in
                                  series (the service lease is per service). It refuses --function
                                  on services with HTTP API routes; its error is shown as is.
                                  Needs draft-deploy in PATH; for feature stage also
                                  DRAFT_DEPLOY_PACKAGE_BUCKET.
Any other value is an error and nothing is deployed.

Examples:
  draft deploy:func:%s gamestats storegamestats
  draft deploy:func:%s gamestats storegamestats otherlambda
  draft deploy:func:%s services/gamestats storegamestats`, stage, stage, stage, stage),
		Args: cobra.MinimumNArgs(2),
		Run: func(c *cobra.Command, args []string) {
			common.ChDir(c)

			if err := deployaction.DeployFunction(env, args[0], args[1:], opts); err != nil {
				log.Exitf(1, "deploy:func:%s failed: %v", stage, err)
			}
		},
	}
	addRolloutFlag(cmd, &opts)
	return cmd
}

func addRolloutFlag(cmd *cobra.Command, opts *deployaction.Options) {
	cmd.Flags().StringVar(&opts.Rollout, "rollout", "",
		"Rollout strategy passed to draft-deploy: direct or gradual (default: draft-deploy's own; ignored for Serverless services)")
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
  absent, empty or serverless-go  Serverless (npm run deploy).
  draft-deploy                    draft-deploy deploy, with its state table and package
                                  bucket so deploys are recoverable. Needs draft-deploy
                                  in PATH; for feature stage also DRAFT_DEPLOY_PACKAGE_BUCKET.
                                  In prod it is refused: prod is deployed only by CI (tag),
                                  with a progressive rollout.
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
				log.Exitf(1, "one or more deploys failed")
			}
		},
	}
	addRolloutFlag(cmd, &opts)
	return cmd
}
