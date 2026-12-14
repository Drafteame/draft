package deploy

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDeployTypeOf(t *testing.T) {
	const mapping = "deploy:\n  type:\n    dev: draft-deploy\n    feature: serverless-go\n    prod: serverless-go\n"
	tests := []struct {
		name    string
		file    *string // nil: no deploy.yml
		stage   string
		want    string
		wantErr bool
	}{
		{name: "string", file: ptr("deploy:\n  type: serverless-go\n"), stage: "dev", want: "serverless-go"},
		{name: "string draft-deploy applies to every stage", file: ptr("deploy:\n  type: draft-deploy\n"), stage: "prod", want: "draft-deploy"},
		{name: "map dev", file: ptr(mapping), stage: "dev", want: "draft-deploy"},
		{name: "map feature", file: ptr(mapping), stage: "feature", want: "serverless-go"},
		{name: "map stage missing", file: ptr("deploy:\n  type:\n    dev: draft-deploy\n"), stage: "prod", want: ""},
		{name: "absent file", file: nil, stage: "dev", want: ""},
		{name: "absent deploy.type", file: ptr("deploy:\n  envs:\n    A: b\n"), stage: "dev", want: ""},
		{name: "empty value", file: ptr("deploy:\n  type: \"\"\n"), stage: "dev", want: ""},
		{name: "null value", file: ptr("deploy:\n  type:\n"), stage: "dev", want: ""},
		{name: "unparseable", file: ptr("deploy: [\n"), stage: "dev", wantErr: true},
		{name: "map entry not a string", file: ptr("deploy:\n  type:\n    dev: [a]\n"), stage: "dev", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if tt.file != nil {
				writeFile(t, filepath.Join(dir, "deploy.yml"), *tt.file)
			}
			got, err := deployTypeOf(dir, tt.stage)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func ptr(s string) *string { return &s }

func TestToolForType(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want tool
	}{{"", toolServerless}, {"serverless-go", toolServerless}, {"draft-deploy", toolDraftDeploy}} {
		got, err := toolForType("/svc", "dev", tc.in)
		if err != nil || got != tc.want {
			t.Fatalf("toolForType(%q) = %v, %v; want %v", tc.in, got, err, tc.want)
		}
	}

	_, err := toolForType("/svc", "dev", "ecs-go")
	if err == nil || !strings.Contains(err.Error(), `"ecs-go"`) || !strings.Contains(err.Error(), "supported") {
		t.Fatalf("unknown type must be a clear error, got %v", err)
	}
}

func TestResolveServiceByPath(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "deploy.yml"), "deploy:\n  type:\n    dev: draft-deploy\n")
	writeFile(t, filepath.Join(dir, "service.pkl"), "amends \"x\"\nname = \"usertracking\"\n")

	svc, err := resolveService(dir, "dev")
	if err != nil {
		t.Fatal(err)
	}
	if svc.Tool != toolDraftDeploy || svc.Name != "usertracking" || svc.Dir != dir {
		t.Fatalf("unexpected service %+v", svc)
	}

	svc, err = resolveService(dir, "feature")
	if err != nil {
		t.Fatal(err)
	}
	if svc.Tool != toolServerless {
		t.Fatalf("stage missing in map must be Serverless, got %+v", svc)
	}

	writeFile(t, filepath.Join(dir, "deploy.yml"), "deploy:\n  type: nope\n")
	if _, err := resolveService(dir, "dev"); err == nil {
		t.Fatal("unknown type must fail")
	}
}

func TestFindServiceByNameSlsAndPkl(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "services/sls/serverless.yml"), "service: alpha\n")
	writeFile(t, filepath.Join(root, "services/pkl/service.pkl"), "amends \"x\"\nname = \"beta\"\n")
	// Nested name inside a function must not count; worktrees are skipped.
	writeFile(t, filepath.Join(root, "services/nested/service.pkl"), "funcs {\n  name = \"beta\"\n}\n")
	writeFile(t, filepath.Join(root, ".worktrees/x/services/pkl/service.pkl"), "name = \"beta\"\n")

	got, err := findServiceByName(root, "beta")
	if err != nil {
		t.Fatal(err)
	}
	want := []serviceMatch{{Dir: filepath.Join(root, "services/pkl"), Tool: toolDraftDeploy}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}

	got, err = findServiceByName(root, "alpha")
	if err != nil || len(got) != 1 || got[0].Tool != toolServerless {
		t.Fatalf("serverless.yml lookup failed: %+v %v", got, err)
	}
}

func TestPickMatchDeployYmlDecides(t *testing.T) {
	root := t.TempDir()
	sls := filepath.Join(root, "services/old")
	pkl := filepath.Join(root, "services/new")
	writeFile(t, filepath.Join(sls, "deploy.yml"), "deploy:\n  type: serverless-go\n")
	writeFile(t, filepath.Join(pkl, "deploy.yml"), "deploy:\n  type: draft-deploy\n")
	matches := []serviceMatch{{Dir: sls, Tool: toolServerless}, {Dir: pkl, Tool: toolDraftDeploy}}

	// Both agree with their own deploy.yml: genuinely ambiguous.
	if _, err := pickMatch("svc", "dev", matches); err == nil {
		t.Fatal("two agreeing matches must be ambiguous")
	}

	// Same name, same dir with both files: deploy.yml picks.
	both := t.TempDir()
	writeFile(t, filepath.Join(both, "deploy.yml"), "deploy:\n  type:\n    dev: draft-deploy\n    prod: serverless-go\n")
	dup := []serviceMatch{{Dir: both, Tool: toolServerless}, {Dir: both, Tool: toolDraftDeploy}}
	got, err := pickMatch("svc", "dev", dup)
	if err != nil || got.Tool != toolDraftDeploy {
		t.Fatalf("dev must pick draft-deploy, got %+v %v", got, err)
	}
	got, err = pickMatch("svc", "prod", dup)
	if err != nil || got.Tool != toolServerless {
		t.Fatalf("prod must pick serverless, got %+v %v", got, err)
	}

	if _, err := pickMatch("svc", "dev", nil); err == nil {
		t.Fatal("no match must fail")
	}
}

func TestSanitizeRequestID(t *testing.T) {
	if got := sanitizeRequestID("local-ni co/ñ-svc@dev:abc"); got != "local-ni-co---svc-dev-abc" {
		t.Fatalf("got %q", got)
	}

	long := strings.Repeat("a", 200)
	got := sanitizeRequestID(long)
	if len(got) != maxRequestIDLen {
		t.Fatalf("len = %d, want %d", len(got), maxRequestIDLen)
	}
	if got2 := sanitizeRequestID(strings.Repeat("a", 199) + "b"); got2 == got {
		t.Fatal("distinct long inputs must stay distinct")
	}
	if invalidRequestIDChars.MatchString(got) {
		t.Fatalf("invalid chars in %q", got)
	}
}

func TestNewRequestID(t *testing.T) {
	ts := time.Date(2026, 12, 14, 10, 30, 5, 0, time.UTC)
	got := newRequestID("nico", "usertracking", "dev", "abc1234", ts)
	if want := "local-nico-usertracking-dev-abc1234-20261214T103005Z"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if got := newRequestID("", "s", "dev", "", ts); got != "local-unknown-s-dev-nogit-20261214T103005Z" {
		t.Fatalf("defaults: %q", got)
	}
}

func TestRecoveryStore(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

	table, bucket, err := recoveryStore("dev", env(nil))
	if err != nil || table != "draft_deploy_state" || bucket != "draft-deploy-packages-dev" {
		t.Fatalf("dev: %q %q %v", table, bucket, err)
	}
	if _, bucket, _ = recoveryStore("prod", env(nil)); bucket != "draft-deploy-packages-prod" {
		t.Fatalf("prod bucket %q", bucket)
	}
	if _, _, err = recoveryStore("feature", env(nil)); err == nil || !strings.Contains(err.Error(), "DRAFT_DEPLOY_PACKAGE_BUCKET") {
		t.Fatalf("feature without bucket must fail naming the env var, got %v", err)
	}
	table, bucket, err = recoveryStore("feature", env(map[string]string{
		"DRAFT_DEPLOY_PACKAGE_BUCKET": "my-bucket", "DRAFT_DEPLOY_STATE_TABLE": "my_table",
	}))
	if err != nil || table != "my_table" || bucket != "my-bucket" {
		t.Fatalf("feature override: %q %q %v", table, bucket, err)
	}
}

func TestDraftDeployArgs(t *testing.T) {
	got := draftDeployArgs(DevEnv, "/r/svc", "draft-deploy-packages-dev", "draft_deploy_state", "rid", "", "")
	want := []string{
		"deploy", "--service-dir", "/r/svc", "--stage", "dev", "--profile", "draftea-dev", "--source", "local",
		"--state-table", "draft_deploy_state", "--package-bucket", "draft-deploy-packages-dev", "--request-id", "rid",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %v\nwant %v", got, want)
	}

	got = draftDeployArgs(FeatureEnv, "/r/svc", "b", "t", "rid", "gradual", "fn1")
	want = []string{
		"deploy", "--service-dir", "/r/svc", "--stage", "feature", "--profile", "draftea-feature", "--source", "local",
		"--state-table", "t", "--package-bucket", "b", "--request-id", "rid", "--rollout", "gradual", "--function", "fn1",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %v\nwant %v", got, want)
	}
}

func TestRejectProd(t *testing.T) {
	err := rejectProd(ProdEnv, service{Name: "usertracking", Tool: toolDraftDeploy})
	if err == nil || !strings.Contains(err.Error(), "only by CI") || !strings.Contains(err.Error(), "progressive") {
		t.Fatalf("prod draft-deploy must be rejected with the CI message, got %v", err)
	}
	if err := rejectProd(ProdEnv, service{Tool: toolServerless}); err != nil {
		t.Fatalf("prod Serverless must be unchanged, got %v", err)
	}
	if err := rejectProd(DevEnv, service{Tool: toolDraftDeploy}); err != nil {
		t.Fatalf("dev draft-deploy must be allowed, got %v", err)
	}
}

// stubRunner replaces the draft-deploy seams and records each invocation.
func stubRunner(t *testing.T, failOn int) *[][]string {
	t.Helper()
	var calls [][]string
	origLook, origRun, origNow, origUser, origSHA := lookPath, runDraftDeploy, now, currentUser, gitShortSHA
	t.Cleanup(func() {
		lookPath, runDraftDeploy, now, currentUser, gitShortSHA = origLook, origRun, origNow, origUser, origSHA
	})

	lookPath = func(string) (string, error) { return "/bin/draft-deploy", nil }
	runDraftDeploy = func(args []string) error {
		calls = append(calls, args)
		if failOn == len(calls) {
			return errors.New("exit status 1")
		}
		return nil
	}
	now = func() time.Time { return time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC) }
	currentUser = func() string { return "nico" }
	gitShortSHA = func(string) string { return "abc1234" }
	return &calls
}

func draftDeployDir(t *testing.T, name string) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "deploy.yml"), "deploy:\n  type: draft-deploy\n")
	writeFile(t, filepath.Join(dir, "service.pkl"), "name = \""+name+"\"\n")
	return dir
}

func TestDeployServiceDraftDeployExactArgs(t *testing.T) {
	calls := stubRunner(t, 0)
	dir := draftDeployDir(t, "usertracking")

	res := DeployService(DevEnv, []string{dir}, Options{Rollout: "direct"})
	if len(res) != 1 || res[0].Err != nil {
		t.Fatalf("unexpected result %+v", res)
	}
	want := []string{
		"deploy", "--service-dir", dir, "--stage", "dev", "--profile", "draftea-dev", "--source", "local",
		"--state-table", "draft_deploy_state", "--package-bucket", "draft-deploy-packages-dev",
		"--request-id", "local-nico-usertracking-dev-abc1234-20261214T100000Z", "--rollout", "direct",
	}
	if len(*calls) != 1 || !reflect.DeepEqual((*calls)[0], want) {
		t.Fatalf("got  %v\nwant %v", *calls, want)
	}
}

func TestDeployServiceRejectsProdWithoutRunning(t *testing.T) {
	calls := stubRunner(t, 0)
	dir := draftDeployDir(t, "usertracking")

	res := DeployService(ProdEnv, []string{dir}, Options{})
	if res[0].Err == nil || !strings.Contains(res[0].Err.Error(), "only by CI") {
		t.Fatalf("prod must be rejected, got %v", res[0].Err)
	}
	if len(*calls) != 0 {
		t.Fatalf("nothing may run, got %v", *calls)
	}
}

func TestDeployServiceUnknownTypeRunsNothing(t *testing.T) {
	calls := stubRunner(t, 0)
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "deploy.yml"), "deploy:\n  type: ecs-go\n")

	res := DeployService(DevEnv, []string{dir}, Options{})
	if res[0].Err == nil || !strings.Contains(res[0].Err.Error(), "ecs-go") {
		t.Fatalf("unknown type must fail clearly, got %v", res[0].Err)
	}
	if len(*calls) != 0 {
		t.Fatalf("nothing may run, got %v", *calls)
	}
}

func TestDeployServiceInvalidRollout(t *testing.T) {
	calls := stubRunner(t, 0)
	res := DeployService(DevEnv, []string{draftDeployDir(t, "s")}, Options{Rollout: "canary"})
	if res[0].Err == nil || len(*calls) != 0 {
		t.Fatalf("invalid rollout must fail before running: %v %v", res[0].Err, *calls)
	}
}

func TestDeployServiceDraftDeployMissingBinary(t *testing.T) {
	calls := stubRunner(t, 0)
	lookPath = func(string) (string, error) { return "", errors.New("not found") }

	res := DeployService(DevEnv, []string{draftDeployDir(t, "s")}, Options{})
	if res[0].Err == nil || !strings.Contains(res[0].Err.Error(), "devenv") || len(*calls) != 0 {
		t.Fatalf("missing binary must explain how to get it: %v %v", res[0].Err, *calls)
	}
}

func TestDeployServiceFeatureNeedsBucket(t *testing.T) {
	calls := stubRunner(t, 0)
	t.Setenv("DRAFT_DEPLOY_PACKAGE_BUCKET", "")

	res := DeployService(FeatureEnv, []string{draftDeployDir(t, "s")}, Options{})
	if res[0].Err == nil || !strings.Contains(res[0].Err.Error(), "DRAFT_DEPLOY_PACKAGE_BUCKET") || len(*calls) != 0 {
		t.Fatalf("feature without bucket must be rejected: %v %v", res[0].Err, *calls)
	}
}

func TestDeployFunctionDraftDeployInSeries(t *testing.T) {
	calls := stubRunner(t, 1) // first function fails, the second must still run
	dir := draftDeployDir(t, "usertracking")

	err := DeployFunction(DevEnv, dir, []string{"fn1", "fn2"}, Options{})
	if err == nil {
		t.Fatal("a failed function must fail the command")
	}
	if len(*calls) != 2 {
		t.Fatalf("want one run per function, got %v", *calls)
	}
	for i, fn := range []string{"fn1", "fn2"} {
		args := (*calls)[i]
		if args[len(args)-2] != "--function" || args[len(args)-1] != fn {
			t.Fatalf("run %d must end with --function %s, got %v", i, fn, args)
		}
	}
	if (*calls)[0][14] == (*calls)[1][14] {
		t.Fatalf("each function needs its own request id: %v", (*calls)[0][14])
	}
}

func TestDeployFunctionRejectsProd(t *testing.T) {
	calls := stubRunner(t, 0)
	err := DeployFunction(ProdEnv, draftDeployDir(t, "s"), []string{"fn"}, Options{})
	if err == nil || !strings.Contains(err.Error(), "only by CI") || len(*calls) != 0 {
		t.Fatalf("prod must be rejected without running: %v %v", err, *calls)
	}
}
