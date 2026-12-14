package newservice

import (
	"errors"

	"github.com/Drafteame/draft/internal/pkg/exec"
	"github.com/Drafteame/draft/internal/pkg/log"
	"github.com/Drafteame/draft/internal/templates"
)

func (ns *NewService) postCreate() error {
	switch ns.input.ServiceFramework {
	case "sls":
		if err := ns.fixOtel(); err != nil {
			return err
		}

		return ns.updateSlsPlugins()
	case templates.FrameworkDraftDeploy:
		ns.resolvePklProject()

		return nil
	default:
		return errors.New("unknown service framework")
	}
}

// resolvePkl runs `pkl project resolve`; a variable so tests do not reach the package registry.
var resolvePkl = func(servicePath string) error {
	_, err := exec.Command("pkl project resolve " + servicePath)

	return err
}

// resolvePklProject writes PklProject.deps.json. It needs network access to the
// package registry, so a failure is a warning: the file can be generated later.
func (ns *NewService) resolvePklProject() {
	if err := resolvePkl(ns.input.ServicePath); err != nil {
		log.Warnf("could not run `pkl project resolve %s`, run it before the first render: %s", ns.input.ServicePath, err.Error())
	}

	log.Warn("service.pkl has no collector config layer version: set otelConfigLayerVersions for each stage before deploying (DEV-952)")
}
