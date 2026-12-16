package deploy

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	deployaction "github.com/Drafteame/draft/internal/actions/deploy"
)

func TestExitCode(t *testing.T) {
	watched := &deployaction.ExitError{Code: 3, Err: errors.New("run failed")}
	tests := []struct {
		name    string
		results []deployaction.DeployResult
		want    int
	}{
		{"plain failure", []deployaction.DeployResult{{Name: "a", Err: errors.New("x")}}, 1},
		{"watched run", []deployaction.DeployResult{{Name: "a", Err: watched}}, 3},
		{"wrapped", []deployaction.DeployResult{{Name: "a", Err: fmt.Errorf("wrap: %w", watched)}}, 3},
		{"first coded failure wins", []deployaction.DeployResult{{Name: "a", Err: errors.New("x")}, {Name: "b", Err: watched}}, 3},
	}
	for _, tt := range tests {
		if got := exitCode(tt.results); got != tt.want {
			t.Errorf("%s: got %d, want %d", tt.name, got, tt.want)
		}
	}
}

// The workflow inputs, as flags. Every one is optional and empty by default: unset, the service's own values apply.
var draftDeployFlags = []string{
	"strategy", "steps", "step-seconds", "bake-seconds", "watch-seconds", "error-threshold", "min-invocations",
	"evaluation-seconds", "metrics-delay-seconds", "traffic-lookback-seconds", "concurrency", "keep-versions",
	"wait-busy", "reason", "allow-older", "safe", "dry-run", "watch", "yes",
}

func TestBothCommandsTakeTheDraftDeployFlags(t *testing.T) {
	cmds := map[string]*cobra.Command{
		"deploy:<stage>":      NewServiceCmd(deployaction.DevEnv),
		"deploy:func:<stage>": NewFuncCmd(deployaction.DevEnv),
	}
	for name, cmd := range cmds {
		for _, f := range draftDeployFlags {
			if cmd.Flags().Lookup(f) == nil {
				t.Errorf("%s needs --%s", name, f)
			}
		}
		if cmd.Flags().Lookup("rollout") != nil {
			t.Errorf("%s: the strategy flag is --strategy", name)
		}
	}
}

func TestFunctionsFlagOnlyOnTheServiceCommand(t *testing.T) {
	if NewServiceCmd(deployaction.DevEnv).Flags().Lookup("functions") == nil {
		t.Error("deploy:<stage> needs --functions")
	}
	if NewFuncCmd(deployaction.DevEnv).Flags().Lookup("functions") != nil {
		t.Error("deploy:func takes the functions as arguments")
	}
}

func TestFlagsAreUnsetByDefault(t *testing.T) {
	for _, cmd := range []*cobra.Command{NewServiceCmd(deployaction.DevEnv), NewFuncCmd(deployaction.DevEnv)} {
		cmd.Flags().VisitAll(func(f *pflag.Flag) {
			if f.Name == "help" {
				return
			}
			if f.DefValue != "" && f.DefValue != "false" && f.DefValue != "[]" {
				t.Errorf("--%s defaults to %q: a default would be sent and override service.pkl", f.Name, f.DefValue)
			}
		})
	}
}

func TestHelpSaysTheDefaultsAreEnough(t *testing.T) {
	for _, flag := range []string{"strategy", "steps", "concurrency", "wait-busy", "allow-older", "safe"} {
		usage := NewServiceCmd(deployaction.DevEnv).Flags().Lookup(flag).Usage
		if !strings.HasPrefix(usage, "Generally leave") {
			t.Errorf("--%s help must start by saying it is generally not needed: %q", flag, usage)
		}
	}
	if long := NewServiceCmd(deployaction.DevEnv).Long; !strings.Contains(long, "Generally you do not need any of the optional flags") {
		t.Error("the long help must say the defaults are generally enough")
	}
}
