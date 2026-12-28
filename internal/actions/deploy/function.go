package deploy

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"sync"

	"github.com/Drafteame/draft/internal/pkg/files"
	"github.com/Drafteame/draft/internal/pkg/log"
)

const deployRegion = "us-east-2"

// DeployFunction packages and deploys one or more Lambda functions using the given env config.
// Serverless services are packaged with sls and updated through the AWS CLI; draft-deploy
// services dispatch the "Manual deploy (V3)" workflow with these functions, since their aliases
// are only moved by draft-deploy, in the workflow. ECS services have no functions: an error.
// serviceArg can be a service name or a path. All functions must belong to the same service.
func DeployFunction(env EnvConfig, serviceArg string, functionNames []string, opts Options) error {
	svc, err := resolveService(serviceArg, env.Stage())
	if err != nil {
		return err
	}

	if svc.Tool == toolECS {
		return fmt.Errorf("%s is deployed to ECS (%s) and has no functions: deploy the whole service with draft deploy:%s",
			svc.Name, typeECSGo, env.Stage())
	}

	if svc.Tool == toolDraftDeploy {
		opts.Params.Functions = functionNames
		return deployDraftDeployService(env, svc, opts)
	}

	if flags := opts.draftDeployFlags(); len(flags) > 0 {
		return fmt.Errorf("%s apply only to draft-deploy services: %s is deployed with Serverless", strings.Join(flags, ", "), svc.Name)
	}

	absPath := svc.Dir
	skip, err := validateServiceDir(svc)
	if err != nil {
		return err
	}
	if skip {
		log.Warnf("Skipping %s: .deployignore found", absPath)
		return nil
	}

	stage := env.Stage()

	log.Info("Fetching AWS Account ID...")
	accountID, err := getAccountID(env.Profile)
	if err != nil {
		return fmt.Errorf("failed to get AWS account ID: %w", err)
	}

	log.Info("Installing dependencies...")
	if err := installDependencies(absPath); err != nil {
		return err
	}

	pkl := usesPkl(absPath)
	configFlag := ""
	if pkl {
		log.Infof("Found %s, rendering to JSON...", serverlessPklFile)
		if err := renderPkl(absPath, stage); err != nil {
			return err
		}
		configFlag = " --config " + serverlessJSONFile
	}

	syncSecretsDry := "false"
	if env.SyncSecretsDry {
		syncSecretsDry = "true"
	}

	// Use the service's local serverless binary, same as `npm run deploy` does
	if !files.Exists(filepath.Join(absPath, "node_modules", ".bin", "sls")) {
		return fmt.Errorf("serverless not found in %s/node_modules/.bin — add it to the service devDependencies", absPath)
	}

	log.Info("Packaging service...")
	packageScript := fmt.Sprintf(
		`cd %q && env STAGE=%s AWS_ACCOUNT=%s SLS_SYNC_SECRETS_DRY=%s ./node_modules/.bin/sls package --stage %s --verbose --aws-profile %s%s`,
		absPath, stage, accountID, syncSecretsDry, stage, env.Profile, configFlag,
	)
	if err := shellStream(packageScript); err != nil {
		return fmt.Errorf("sls package failed: %w", err)
	}

	serviceName, err := serverlessServiceName(absPath, pkl)
	if err != nil {
		return err
	}

	type result struct {
		name string
		err  error
	}

	results := make([]result, len(functionNames))
	var wg sync.WaitGroup

	for i, functionName := range functionNames {
		wg.Add(1)
		go func(i int, functionName string) {
			defer wg.Done()
			results[i] = result{
				name: functionName,
				err:  deployOneFunction(env, absPath, serviceName, stage, functionName),
			}
		}(i, functionName)
	}

	wg.Wait()

	hasError := false
	if len(functionNames) > 1 {
		log.Info("\n─── Deploy Summary ───")
	}
	for _, r := range results {
		if r.err != nil {
			log.Errorf("✗ %s: %v", r.name, r.err)
			hasError = true
		} else {
			log.Successf("✓ %s", r.name)
		}
	}

	if hasError {
		return fmt.Errorf("one or more function deploys failed")
	}
	return nil
}

func deployOneFunction(env EnvConfig, absPath, serviceName, stage, functionName string) error {
	fullLambdaName := fmt.Sprintf("%s-%s-%s", serviceName, stage, functionName)
	log.Infof("Lambda function: %s", fullLambdaName)

	zipFile := filepath.Join(absPath, ".bin", functionName+".zip")
	if !files.Exists(zipFile) {
		return fmt.Errorf(".bin/%s.zip not found — check that the function name matches serverless.yml", functionName)
	}

	if err := updateCodeFromS3(env, serviceName, stage, functionName, fullLambdaName, zipFile); err != nil {
		return err
	}

	log.Info("Waiting for Lambda update to complete...")
	waitScript := fmt.Sprintf(
		`aws lambda wait function-updated --function-name %q --profile %s --region %s`,
		fullLambdaName, env.Profile, deployRegion,
	)
	if out, err := shell(waitScript); err != nil {
		return fmt.Errorf("lambda wait failed: %w\n%s", err, out)
	}

	log.Info("Publishing new version...")
	publishScript := fmt.Sprintf(
		`aws lambda publish-version --function-name %q --profile %s --region %s --output json`,
		fullLambdaName, env.Profile, deployRegion,
	)
	publishOut, err := shell(publishScript)
	if err != nil {
		return fmt.Errorf("lambda publish-version failed: %w\n%s", err, publishOut)
	}

	var publishResult struct {
		Version string `json:"Version"`
	}
	if err := json.Unmarshal([]byte(publishOut), &publishResult); err != nil {
		return fmt.Errorf("failed to parse publish-version response: %w", err)
	}

	log.Info("Fetching aliases...")
	listAliasesScript := fmt.Sprintf(
		`aws lambda list-aliases --function-name %q --profile %s --region %s --output json`,
		fullLambdaName, env.Profile, deployRegion,
	)
	listOut, err := shell(listAliasesScript)
	if err != nil {
		return fmt.Errorf("lambda list-aliases failed: %w\n%s", err, listOut)
	}

	var aliasesResult struct {
		Aliases []struct {
			Name string `json:"Name"`
		} `json:"Aliases"`
	}
	if err := json.Unmarshal([]byte(listOut), &aliasesResult); err != nil {
		return fmt.Errorf("failed to parse list-aliases response: %w", err)
	}

	if len(aliasesResult.Aliases) == 0 {
		log.Infof("Function %s has no aliases, skipping alias update", functionName)
		return nil
	}

	if len(aliasesResult.Aliases) > 1 {
		return fmt.Errorf("function %s has multiple aliases, cannot determine which one to update", functionName)
	}

	aliasName := aliasesResult.Aliases[0].Name

	log.Infof("Updating alias %q → version %s...", aliasName, publishResult.Version)
	updateAliasScript := fmt.Sprintf(
		`aws lambda update-alias --function-name %q --name %s --function-version %s --profile %s --region %s`,
		fullLambdaName, aliasName, publishResult.Version, env.Profile, deployRegion,
	)
	if out, err := shell(updateAliasScript); err != nil {
		return fmt.Errorf("lambda update-alias failed: %w\n%s", err, out)
	}

	return nil
}

func parseServiceName(slsFile string) (string, error) {
	content, err := files.Read(slsFile)
	if err != nil {
		return "", fmt.Errorf("failed to read serverless.yml: %w", err)
	}

	for _, line := range strings.Split(string(content), "\n") {
		if strings.HasPrefix(line, "service:") {
			parts := strings.SplitN(line, ":", 2)
			if len(parts) == 2 {
				return strings.TrimSpace(parts[1]), nil
			}
		}
	}

	return "", fmt.Errorf("could not find 'service:' field in serverless.yml")
}

// updateCodeFromS3 uploads the zip to the deployment bucket of the Serverless stack,
// updates the function code from there and removes the object. The inline upload
// (--zip-file) fails with large packages.
func updateCodeFromS3(env EnvConfig, serviceName, stage, functionName, fullLambdaName, zipFile string) error {
	log.Info("Resolving deployment bucket...")
	bucketScript := fmt.Sprintf(
		`aws cloudformation describe-stack-resource --stack-name %q --logical-resource-id ServerlessDeploymentBucket --query 'StackResourceDetail.PhysicalResourceId' --output text --profile %s --region %s`,
		serviceName+"-"+stage, env.Profile, deployRegion,
	)
	bucketOut, err := shell(bucketScript)
	if err != nil {
		return fmt.Errorf("failed to resolve deployment bucket for stack %s-%s: %w\n%s", serviceName, stage, err, bucketOut)
	}
	bucket := strings.TrimSpace(bucketOut)
	if bucket == "" {
		return fmt.Errorf("deployment bucket of stack %s-%s is empty", serviceName, stage)
	}

	key := fmt.Sprintf("manual-deploy/%s/%s.zip", functionName, now().UTC().Format("20060102T150405Z"))
	uri := fmt.Sprintf("s3://%s/%s", bucket, key)

	log.Infof("Uploading to %s", uri)
	cpScript := fmt.Sprintf(`aws s3 cp %q %q --profile %s --region %s`, zipFile, uri, env.Profile, deployRegion)
	if out, err := shell(cpScript); err != nil {
		return fmt.Errorf("s3 upload failed: %w\n%s", err, out)
	}

	log.Info("Updating Lambda code...")
	updateScript := fmt.Sprintf(
		`aws lambda update-function-code --function-name %q --s3-bucket %q --s3-key %q --profile %s --region %s --output json`,
		fullLambdaName, bucket, key, env.Profile, deployRegion,
	)
	updateOut, updateErr := shell(updateScript)

	// Lambda copies the code on update: the object is no longer needed, whatever the result.
	rmScript := fmt.Sprintf(`aws s3 rm %q --profile %s --region %s`, uri, env.Profile, deployRegion)
	if _, err := shell(rmScript); err != nil {
		log.Warnf("Failed to delete %s, remove it manually", uri)
	}

	if updateErr != nil {
		return fmt.Errorf("lambda update failed: %w\n%s", updateErr, updateOut)
	}
	return nil
}
