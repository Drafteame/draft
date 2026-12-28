package deploy

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestWorkflowArgsSendsOnlyTheParametersThatAreSet(t *testing.T) {
	all := Options{Params: DeployParams{
		Functions: []string{"a", "b"}, Strategy: "gradual", Steps: "5,20,50,75", StepSeconds: "30", BakeSeconds: "120",
		WatchSeconds: "60", ErrorThreshold: "0.05", MinInvocations: "10", EvaluationSeconds: "60", MetricsDelaySeconds: "90",
		TrafficLookbackSeconds: "300", Concurrency: "4", KeepVersions: "3", WaitBusy: "20m", Reason: "drift",
		AllowOlder: true, DryRun: true,
	}, Safe: true}
	got := strings.Join(workflowArgs("dev", "feat/x", "svc", all), " ")
	want := "workflow run deploy_manual_v3.yml --repo Drafteame/api --ref main -f stage=dev -f version=feat/x -f service=svc" +
		" -f functions=a,b -f strategy=gradual -f steps=5,20,50,75 -f step_seconds=30 -f bake_seconds=120 -f watch_seconds=60" +
		" -f error_threshold=0.05 -f min_invocations=10 -f evaluation_seconds=60 -f metrics_delay_seconds=90" +
		" -f traffic_lookback_seconds=300 -f concurrency=4 -f keep_versions=3 -f wait_busy=20m -f reason=drift" +
		" -f allow_older=true -f dry_run=true -f safe_deploy=true"
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestEmptyParametersAreNotSent(t *testing.T) {
	opts := Options{Params: DeployParams{Strategy: "", Steps: "   ", Functions: []string{}, Concurrency: ""}}
	got := workflowArgs("dev", "b", "s", opts)
	want := workflowArgs("dev", "b", "s", Options{})
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("empty values must send nothing:\ngot  %v\nwant %v", got, want)
	}
}

func TestEachParameterGoesToItsOwnInput(t *testing.T) {
	cases := map[string]DeployParams{
		"strategy":                 {Strategy: "v"},
		"steps":                    {Steps: "v"},
		"step_seconds":             {StepSeconds: "v"},
		"bake_seconds":             {BakeSeconds: "v"},
		"watch_seconds":            {WatchSeconds: "v"},
		"error_threshold":          {ErrorThreshold: "v"},
		"min_invocations":          {MinInvocations: "v"},
		"evaluation_seconds":       {EvaluationSeconds: "v"},
		"metrics_delay_seconds":    {MetricsDelaySeconds: "v"},
		"traffic_lookback_seconds": {TrafficLookbackSeconds: "v"},
		"concurrency":              {Concurrency: "v"},
		"keep_versions":            {KeepVersions: "v"},
		"wait_busy":                {WaitBusy: "v"},
		"reason":                   {Reason: "v"},
	}
	for name, p := range cases {
		args := workflowArgs("dev", "b", "s", Options{Params: p})
		if tail := args[len(args)-2:]; !reflect.DeepEqual(tail, []string{"-f", name + "=v"}) {
			t.Errorf("%s: got %v", name, tail)
		}
	}
}

func TestRunTitleFollowsTheRunNameOfTheWorkflow(t *testing.T) {
	cases := []struct {
		p    DeployParams
		want string
	}{
		{DeployParams{}, "Manual deploy V3: (dev) svc feat/x"},
		{DeployParams{Functions: []string{"a", "b"}}, "Manual deploy V3: (dev) svc feat/x [a,b]"},
		{DeployParams{DryRun: true}, "Manual deploy V3: (dev) svc feat/x (dry run)"},
		{DeployParams{Functions: []string{"a"}, DryRun: true, Steps: "5"}, "Manual deploy V3: (dev) svc feat/x [a] (dry run)"},
	}
	for _, c := range cases {
		if got := runTitle("dev", "svc", "feat/x", c.p); got != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
}

func TestFindRunMatchesTheTitleWithFunctionsAndDryRun(t *testing.T) {
	f := newFakeEnv(t)
	f.answers["gh run list"] = `[
	  {"databaseId": 1, "displayTitle": "Manual deploy V3: (dev) usertracking feat/live", "url": "https://github.com/Drafteame/api/actions/runs/1", "createdAt": "2026-12-14T10:00:07Z"},
	  {"databaseId": 2, "displayTitle": "Manual deploy V3: (dev) usertracking feat/live [fn1] (dry run)", "url": "https://github.com/Drafteame/api/actions/runs/2", "createdAt": "2026-12-14T10:00:08Z"}
	]`
	p := DeployParams{Functions: []string{"fn1"}, DryRun: true}
	if url, id := findRun("", draftDeployWorkflow, runTitle("dev", "usertracking", "feat/live", p), now()); id != "2" || !strings.HasSuffix(url, "/2") {
		t.Fatalf("got %q %q", url, id)
	}
}

func TestDeployServiceSendsTheParameters(t *testing.T) {
	f := newFakeEnv(t)
	opts := Options{Params: DeployParams{Strategy: "gradual", Steps: "5,50", Functions: []string{"fn1"}}}
	if res := DeployService(DevEnv, []string{draftDeployDir(t)}, opts); res[0].Err != nil {
		t.Fatal(res[0].Err)
	}
	want := dispatch + " -f functions=fn1 -f strategy=gradual -f steps=5,50"
	if got := f.dispatched(); !reflect.DeepEqual(got, []string{want}) {
		t.Fatalf("dispatch = %v, want %q", got, want)
	}
}

func TestDryRunDoesNotAskBeforeOverwriting(t *testing.T) {
	f := newFakeEnv(t)
	// Someone else deployed another branch a minute ago: a real deploy would ask.
	f.answers["draft-deploy status"] = `{"registered":true,"live":{"actor":"someone","branch":"feat/other","finishedAt":"2026-12-14T09:59:00Z"}}`
	f.reply = "n"

	if res := DeployService(DevEnv, []string{draftDeployDir(t)}, Options{}); res[0].Err == nil || len(f.questions) != 1 {
		t.Fatalf("a real deploy must ask and honor the no: %v %v", res[0].Err, f.questions)
	}

	f.questions, f.calls = nil, nil
	res := DeployService(DevEnv, []string{draftDeployDir(t)}, Options{Params: DeployParams{DryRun: true}})
	if res[0].Err != nil || len(f.questions) != 0 {
		t.Fatalf("a dry run must not ask: %v %v", res[0].Err, f.questions)
	}
	if got := f.dispatched(); !reflect.DeepEqual(got, []string{dispatch + " -f dry_run=true"}) {
		t.Fatalf("dispatch = %v", got)
	}
	for _, c := range f.calls {
		if strings.Contains(c, "draft-deploy status") {
			t.Fatalf("a dry run must not even read the status: %v", f.calls)
		}
	}
}

func TestParametersAreRefusedForServerless(t *testing.T) {
	cases := map[string]Options{
		"--steps":       {Params: DeployParams{Steps: "5"}},
		"--dry-run":     {Params: DeployParams{DryRun: true}},
		"--functions":   {Params: DeployParams{Functions: []string{"a"}}},
		"--allow-older": {Params: DeployParams{AllowOlder: true}},
	}
	for flag, opts := range cases {
		f := newFakeShell(t)
		dir := slsServiceDir(t, "package.json")
		res := DeployService(DevEnv, []string{dir}, opts)
		if res[0].Err == nil || !strings.Contains(res[0].Err.Error(), flag) || !strings.Contains(res[0].Err.Error(), "draft-deploy") {
			t.Errorf("%s: err = %v", flag, res[0].Err)
		}
		if len(f.scripts) != 0 {
			t.Errorf("%s: nothing may run for a refused service, got %v", flag, f.scripts)
		}
	}
}

func TestParametersAreRefusedForServerlessFunctions(t *testing.T) {
	f := newFakeShell(t)
	dir := functionDir(t, false)
	err := DeployFunction(DevEnv, dir, []string{"hello"}, Options{Params: DeployParams{Strategy: "gradual"}})
	if err == nil || !strings.Contains(err.Error(), "--strategy") {
		t.Fatalf("err = %v", err)
	}
	if len(f.scripts) != 0 {
		t.Fatalf("nothing may run, got %v", f.scripts)
	}
	_ = filepath.Join
}
