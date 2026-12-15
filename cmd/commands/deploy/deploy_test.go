package deploy

import (
	"errors"
	"fmt"
	"testing"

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

func TestWatchFlagOnlyOnTheServiceCommand(t *testing.T) {
	if NewServiceCmd(deployaction.DevEnv).Flags().Lookup("watch") == nil {
		t.Error("deploy:<stage> needs --watch")
	}
	if NewFuncCmd(deployaction.DevEnv).Flags().Lookup("watch") != nil {
		t.Error("deploy:func has no run to watch")
	}
	for _, c := range []string{"safe", "yes"} {
		if NewServiceCmd(deployaction.DevEnv).Flags().Lookup(c) == nil {
			t.Errorf("deploy:<stage> needs --%s", c)
		}
		if NewFuncCmd(deployaction.DevEnv).Flags().Lookup(c) != nil {
			t.Errorf("deploy:func has no --%s", c)
		}
	}
	for _, c := range []string{"rollout"} {
		if NewServiceCmd(deployaction.DevEnv).Flags().Lookup(c) != nil {
			t.Errorf("--%s is not offered until the workflow has the input", c)
		}
	}
}
