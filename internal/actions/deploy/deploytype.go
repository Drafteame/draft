package deploy

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

const deployFile = "deploy.yml"

// Deploy types declared in deploy.yml (`deploy.type`).
const (
	typeServerlessGo = "serverless-go"
	typeDraftDeploy  = "draft-deploy"
	typeECSGo        = "ecs-go"
)

// tool is the deploy tool a service uses for a stage.
type tool int

const (
	toolServerless tool = iota
	toolDraftDeploy
	toolECS
)

func (t tool) String() string {
	switch t {
	case toolDraftDeploy:
		return typeDraftDeploy
	case toolECS:
		return typeECSGo
	default:
		return "serverless"
	}
}

// deployTypeOf returns the raw deploy.type of the service in dir for stage, with
// the same semantics as CI (deploy_type_of in backend-ci):
//   - a string applies to every stage;
//   - a mapping applies the entry of the stage, and a stage without entry is empty;
//   - a missing file, a missing deploy.type or a null value is empty.
//
// A deploy.yml that does not parse is an error: guessing Serverless for a
// service that may already be managed by draft-deploy would be unsafe.
func deployTypeOf(dir, stage string) (string, error) {
	path := filepath.Join(dir, deployFile)
	content, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("reading %s: %w", path, err)
	}

	var doc struct {
		Deploy struct {
			Type yaml.Node `yaml:"type"`
		} `yaml:"deploy"`
	}
	if err := yaml.Unmarshal(content, &doc); err != nil {
		return "", fmt.Errorf("parsing %s: %w", path, err)
	}

	node := doc.Deploy.Type
	switch node.Kind {
	case 0: // no deploy.type
		return "", nil
	case yaml.ScalarNode:
		return scalarType(&node), nil
	case yaml.MappingNode:
		for i := 0; i+1 < len(node.Content); i += 2 {
			if node.Content[i].Value != stage {
				continue
			}
			v := node.Content[i+1]
			if v.Kind != yaml.ScalarNode {
				return "", fmt.Errorf("%s: deploy.type.%s must be a string", path, stage)
			}
			return scalarType(v), nil
		}
		return "", nil
	default:
		return "", fmt.Errorf("%s: deploy.type must be a string or a map by stage", path)
	}
}

func scalarType(n *yaml.Node) string {
	if n.Tag == "!!null" {
		return ""
	}
	return strings.TrimSpace(n.Value)
}

// toolForType maps a deploy.type to the tool that deploys it. An empty type is
// Serverless; an unknown one is an error so nothing runs with the wrong tool.
func toolForType(dir, stage, deployType string) (tool, error) {
	switch deployType {
	case "", typeServerlessGo:
		return toolServerless, nil
	case typeDraftDeploy:
		return toolDraftDeploy, nil
	case typeECSGo:
		return toolECS, nil
	default:
		return 0, fmt.Errorf(
			"unsupported deploy.type %q for stage %q in %s (supported: %s, %s, %s)",
			deployType, stage, filepath.Join(dir, deployFile), typeServerlessGo, typeDraftDeploy, typeECSGo,
		)
	}
}

// toolOf resolves which tool deploys the service in dir for stage.
func toolOf(dir, stage string) (tool, error) {
	t, err := deployTypeOf(dir, stage)
	if err != nil {
		return 0, err
	}
	return toolForType(dir, stage, t)
}

// deployServiceName returns deploy.envs.SERVICE_NAME of the deploy.yml in dir: the name the CI workflows select a service by
// (it can differ from the name declared in service.pkl).
func deployServiceName(dir string) (string, error) {
	path := filepath.Join(dir, deployFile)
	content, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("reading %s: %w", path, err)
	}

	var doc struct {
		Deploy struct {
			Envs map[string]string `yaml:"envs"`
		} `yaml:"deploy"`
	}
	if err := yaml.Unmarshal(content, &doc); err != nil {
		return "", fmt.Errorf("parsing %s: %w", path, err)
	}

	name := strings.TrimSpace(doc.Deploy.Envs["SERVICE_NAME"])
	if name == "" {
		return "", fmt.Errorf("%s has no deploy.envs.SERVICE_NAME: the workflow selects the service by it", path)
	}
	return name, nil
}

// declaresECS tells whether the deploy.yml in dir deploys to ECS in some stage: deploy.type is ecs-go, or a map by stage with an
// ecs-go entry.
func declaresECS(dir string) bool {
	content, err := os.ReadFile(filepath.Join(dir, deployFile))
	if err != nil {
		return false
	}
	var doc struct {
		Deploy struct {
			Type yaml.Node `yaml:"type"`
		} `yaml:"deploy"`
	}
	if yaml.Unmarshal(content, &doc) != nil {
		return false
	}
	node := doc.Deploy.Type
	switch node.Kind {
	case yaml.ScalarNode:
		return scalarType(&node) == typeECSGo
	case yaml.MappingNode:
		for i := 1; i < len(node.Content); i += 2 {
			if v := node.Content[i]; v.Kind == yaml.ScalarNode && scalarType(v) == typeECSGo {
				return true
			}
		}
	}
	return false
}
