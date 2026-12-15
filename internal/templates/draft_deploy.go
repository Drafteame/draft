package templates

import (
	"fmt"

	"github.com/Drafteame/draft/internal/dtos"
)

// FrameworkDraftDeploy is the ServiceFramework of services deployed with draft-deploy.
const FrameworkDraftDeploy = "dd"

func isDraftDeploy(data any) bool {
	input, ok := data.(dtos.ServiceInput)

	return ok && input.ServiceFramework == FrameworkDraftDeploy
}

// loadDraftDeploy loads the service files of a draft-deploy service: service.pkl,
// PklProject and deploy.yml replace serverless.yml, package.json and config/sls.
func loadDraftDeploy(v *ServiceTemplates, data any) error {
	files := []struct {
		dst  *[]byte
		name string
		path string
	}{
		{&v.ServicePkl, "service.pkl", "tmpl/dd/service.pkl.tmpl"},
		{&v.PklProject, "PklProject", "tmpl/dd/PklProject.tmpl"},
		{&v.DeployYAML, "deploy.yml", "tmpl/dd/deploy.yml.tmpl"},
	}

	for _, f := range files {
		content, err := loadTemplate(f.name, f.path, data, dd)
		if err != nil {
			return err
		}

		*f.dst = content
	}

	if err := loadDepsGo(v, data); err != nil {
		return err
	}

	if err := loadConfigApp(v, data); err != nil {
		return err
	}

	return loadLambda(v, data)
}

// LambdaConfigPkl renders the lambda-config.pkl of a lambda of the given type
// ("plain", "http", "sqs", "snssqs", "cron" or "custom").
func LambdaConfigPkl(lambdaType string, data any) ([]byte, error) {
	path := fmt.Sprintf("tmpl/dd/native/%s/lambda-config.pkl.tmpl", lambdaType)

	return loadTemplate("lambda-config.pkl", path, data, dd)
}
