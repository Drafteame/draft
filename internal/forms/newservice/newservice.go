package newservice

import (
	"github.com/Drafteame/draft/internal/data"
	"github.com/Drafteame/draft/internal/dtos"
	"github.com/Drafteame/draft/internal/project"
	"github.com/Drafteame/draft/internal/templates"
)

func GetForm(input *dtos.ServiceInput) error {
	input.ServiceFramework = templates.FrameworkDraftDeploy
	if input.IsLegacy {
		// Legacy services stay on Serverless.
		input.ServiceFramework = "sls"
	}

	input.LambdaName = "helloworld"
	input.LambdaType = "plain"
	input.ReservedConcurrency = "medium.http"
	input.PackageName = data.Meta.PackageName
	input.NextImportTag = data.NextImportTag
	input.NextLambdaImportTag = data.NextLambdaImportTag
	input.NextPklResourceTag = data.NextPklResourceTag
	input.NextPklHTTPAPITag = data.NextPklHTTPAPITag

	if err := baseForm(input); err != nil {
		return err
	}

	input.RoleName = project.CapitalizeServiceName(input.NormalizedServiceName)

	return frameDetails(input)
}
