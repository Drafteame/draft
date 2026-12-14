package deploy

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/Drafteame/draft/internal/pkg/aws"
	"github.com/Drafteame/draft/internal/pkg/exec"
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

	if err := opts.Validate(); err != nil {
		for _, arg := range args {
			results = append(results, DeployResult{Name: arg, Err: err})
		}
		return results
	}

	// The account ID is only needed by Serverless: fetch it on first use.
	var accountID string

	for _, arg := range args {
		log.Infof("\n─── Deploying: %s ───", arg)

		svc, err := resolveService(arg, env.Stage())
		if err != nil {
			results = append(results, DeployResult{Name: arg, Err: err})
			continue
		}

		if svc.Tool == toolDraftDeploy {
			results = append(results, DeployResult{Name: arg, Err: deployDraftDeployService(env, svc, opts)})
			continue
		}

		if accountID == "" {
			log.Info("Fetching AWS Account ID...")
			accountID, err = aws.GetAccountID(env.Profile)
			if err != nil {
				results = append(results, DeployResult{Name: arg, Err: fmt.Errorf("failed to get AWS account ID: %w", err)})
				continue
			}
		}

		if opts.Rollout != "" {
			log.Warnf("--rollout is ignored for Serverless service %s", svc.Name)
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

	errs := deployWithDraftDeploy(env, svc, nil, opts)
	if errs[0] != nil {
		return errs[0]
	}

	log.Successf("✓ Deployed: %s", svc.Dir)
	return nil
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

	script := fmt.Sprintf(
		`cd %q && npm install && env STAGE=%s AWS_ACCOUNT=%s SLS_PARAMS=%q SLS_SYNC_SECRETS_DRY=%s npm run deploy`,
		absPath, stage, accountID, slsParams, syncSecretsDry,
	)

	_, err = exec.Command(script, exec.WithStdout(os.Stdout), exec.WithStderr(os.Stderr))
	if err != nil {
		return fmt.Errorf("deploy failed: %w", err)
	}

	log.Successf("✓ Deployed: %s", absPath)
	return nil
}

// validateServiceDir checks whether a service is eligible for deployment.
// Returns (true, nil) if it should be skipped (.deployignore present),
// (false, err) if its config file (serverless.yml or service.pkl) is missing,
// or (false, nil) if ready to deploy.
func validateServiceDir(svc service) (skip bool, err error) {
	if files.Exists(filepath.Join(svc.Dir, ".deployignore")) {
		return true, nil
	}
	file := serverlessFile
	if svc.Tool == toolDraftDeploy {
		file = pklServiceFile
	}
	if !files.Exists(filepath.Join(svc.Dir, file)) {
		return false, fmt.Errorf("%s not found in %s", file, svc.Dir)
	}
	return false, nil
}
