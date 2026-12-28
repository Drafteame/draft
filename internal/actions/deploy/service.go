package deploy

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Drafteame/draft/internal/pkg/files"
	"github.com/Drafteame/draft/internal/pkg/log"
)

// DeployResult holds the outcome of deploying a single service.
type DeployResult struct {
	Name string // original arg (name or path as passed by user)
	Err  error
}

// DeployService deploys one or more services (by name or path) using the given env config.
// Each service is deployed with the tool its deploy.yml declares for the stage.
func DeployService(env EnvConfig, args []string, opts Options) []DeployResult {
	results := make([]DeployResult, 0, len(args))

	// The account ID is only needed by Serverless: fetch it on first use.
	var accountID string

	for _, arg := range args {
		log.Infof("\n─── Deploying: %s ───", arg)

		svc, err := resolveService(arg, env.Stage())
		if err != nil {
			results = append(results, DeployResult{Name: arg, Err: err})
			continue
		}

		switch svc.Tool {
		case toolDraftDeploy:
			results = append(results, DeployResult{Name: arg, Err: deployDraftDeployService(env, svc, opts)})
			continue
		case toolECS:
			results = append(results, DeployResult{Name: arg, Err: deployECSService(env, svc, opts)})
			continue
		}

		if flags := opts.draftDeployFlags(); len(flags) > 0 {
			results = append(results, DeployResult{Name: arg, Err: fmt.Errorf("%s apply only to draft-deploy services: %s is deployed with Serverless", strings.Join(flags, ", "), arg)})
			continue
		}

		if accountID == "" {
			log.Info("Fetching AWS Account ID...")
			accountID, err = getAccountID(env.Profile)
			if err != nil {
				results = append(results, DeployResult{Name: arg, Err: fmt.Errorf("failed to get AWS account ID: %w", err)})
				continue
			}
		}

		err = deployServiceToDir(env, svc.Dir, accountID)
		results = append(results, DeployResult{Name: arg, Err: err})
	}

	return results
}

func deployDraftDeployService(env EnvConfig, svc service, opts Options) error {
	if err := rejectProd(env, svc); err != nil {
		return err
	}

	skip, err := validateServiceDir(svc)
	if err != nil {
		return err
	}
	if skip {
		log.Warnf("Skipping %s: .deployignore found", svc.Dir)
		return nil
	}

	return dispatchWorkflow(env, svc, opts)
}

func deployServiceToDir(env EnvConfig, absPath, accountID string) error {
	skip, err := validateServiceDir(service{Dir: absPath, Tool: toolServerless})
	if err != nil {
		return err
	}
	if skip {
		log.Warnf("Skipping %s: .deployignore found", absPath)
		return nil
	}

	stage := env.Stage()
	slsParams := fmt.Sprintf("--aws-profile=%s", env.Profile)
	if env.ExtraSLSParams != "" {
		slsParams = fmt.Sprintf("%s %s", slsParams, env.ExtraSLSParams)
	}

	syncSecretsDry := "false"
	if env.SyncSecretsDry {
		syncSecretsDry = "true"
	}

	if usesPkl(absPath) {
		err = deployPklService(env, absPath, accountID, syncSecretsDry)
	} else {
		err = deployYmlService(absPath, stage, accountID, slsParams, syncSecretsDry)
	}
	if err != nil {
		return err
	}

	log.Successf("✓ Deployed: %s", absPath)
	return nil
}

// deployYmlService installs the dependencies and runs the deploy script of the
// service, which calls sls with serverless.yml.
func deployYmlService(absPath, stage, accountID, slsParams, syncSecretsDry string) error {
	if err := installDependencies(absPath); err != nil {
		return err
	}
	script := fmt.Sprintf(
		`cd %q && env STAGE=%s AWS_ACCOUNT=%s SLS_PARAMS=%q SLS_SYNC_SECRETS_DRY=%s npm run deploy`,
		absPath, stage, accountID, slsParams, syncSecretsDry,
	)
	if err := shellStream(script); err != nil {
		return fmt.Errorf("deploy failed: %w", err)
	}
	return nil
}

// deployPklService installs the dependencies, renders serverless.pkl to
// serverless.json and deploys it with sls.
func deployPklService(env EnvConfig, absPath, accountID, syncSecretsDry string) error {
	if err := installDependencies(absPath); err != nil {
		return err
	}
	stage := env.Stage()
	if err := renderPkl(absPath, stage); err != nil {
		return err
	}
	script := fmt.Sprintf(
		`cd %q && env STAGE=%s AWS_ACCOUNT=%s SLS_SYNC_SECRETS_DRY=%s ./node_modules/.bin/sls deploy --stage %s --verbose --aws-profile %s --region %s --config %s`,
		absPath, stage, accountID, syncSecretsDry, stage, env.Profile, deployRegion, serverlessJSONFile,
	)
	if env.ExtraSLSParams != "" {
		script += " " + env.ExtraSLSParams
	}
	if err := shellStream(script); err != nil {
		return fmt.Errorf("deploy failed: %w", err)
	}
	return nil
}

// validateServiceDir checks whether a service is eligible for deployment.
// Returns (true, nil) if it should be skipped (.deployignore present),
// (false, err) if the file its tool needs (serverless.yml, service.pkl or
// Dockerfile) is missing, or (false, nil) if ready to deploy.
func validateServiceDir(svc service) (skip bool, err error) {
	if files.Exists(filepath.Join(svc.Dir, ".deployignore")) {
		return true, nil
	}
	var file string
	switch svc.Tool {
	case toolDraftDeploy:
		file = pklServiceFile
	case toolECS:
		file = dockerfile // the ecs-go preset builds the image with `docker build .` in the service folder
	default:
		if usesPkl(svc.Dir) {
			return false, nil
		}
		file = serverlessFile
	}
	if !files.Exists(filepath.Join(svc.Dir, file)) {
		return false, fmt.Errorf("%s not found in %s", file, svc.Dir)
	}
	return false, nil
}
