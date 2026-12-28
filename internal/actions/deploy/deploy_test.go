package deploy

import (
	"encoding/json"
	"errors"
	"os"
	osexec "os/exec"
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
	}{{"", toolServerless}, {"serverless-go", toolServerless}, {"draft-deploy", toolDraftDeploy}, {"ecs-go", toolECS}} {
		got, err := toolForType("/svc", "dev", tc.in)
		if err != nil || got != tc.want {
			t.Fatalf("toolForType(%q) = %v, %v; want %v", tc.in, got, err, tc.want)
		}
	}

	_, err := toolForType("/svc", "dev", "docker-ecs")
	if err == nil || !strings.Contains(err.Error(), `"docker-ecs"`) || !strings.Contains(err.Error(), "supported") {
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
	// Nested name inside a function must not count; worktrees (.worktrees, .claude/worktrees) are skipped.
	writeFile(t, filepath.Join(root, "services/nested/service.pkl"), "funcs {\n  name = \"beta\"\n}\n")
	writeFile(t, filepath.Join(root, ".worktrees/x/services/pkl/service.pkl"), "name = \"beta\"\n")
	writeFile(t, filepath.Join(root, ".claude/worktrees/y/services/pkl/service.pkl"), "name = \"beta\"\n")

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

func TestWorkflowArgs(t *testing.T) {
	got := workflowArgs("dev", "feat/live", "usertracking", Options{})
	want := []string{
		"workflow", "run", "deploy_manual_v3.yml", "--repo", "Drafteame/api", "--ref", "main",
		"-f", "stage=dev", "-f", "version=feat/live", "-f", "service=usertracking",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %v\nwant %v", got, want)
	}
	for _, a := range got {
		if strings.HasPrefix(a, "groups=") {
			t.Fatal("the dispatch must not send groups")
		}
	}
}

// fakeEnv replaces the command seams. Every command is recorded as "name arg arg"; answers maps a prefix of that line to
// its stdout (the longest prefix wins) and fail maps a prefix to an error.
type fakeEnv struct {
	calls   []string
	streams []string
	answers map[string]string
	fail    map[string]error
	stream  func() error
	sleeps  int
	// questions are what the user was asked; reply is the answer given to each.
	questions []string
	reply     string
}

const (
	okSHA     = "1111111111111111111111111111111111111111"
	otherSHA  = "2222222222222222222222222222222222222222"
	runURL    = "https://github.com/Drafteame/api/actions/runs/987654"
	dispatch  = "gh workflow run deploy_manual_v3.yml --repo Drafteame/api --ref main -f stage=dev -f version=feat/live -f service=usertracking"
	gitPrefix = "git -C "
)

func newFakeEnv(t *testing.T) *fakeEnv {
	t.Helper()
	f := &fakeEnv{answers: map[string]string{}, fail: map[string]error{}}
	origRun, origStream, origSleep, origNow, origAsk := runCmd, streamCmd, sleep, now, ask
	t.Cleanup(func() { runCmd, streamCmd, sleep, now, ask = origRun, origStream, origSleep, origNow, origAsk })
	ask = func(q string) (string, error) {
		f.questions = append(f.questions, q)
		return f.reply, nil
	}

	runCmd = func(name string, args ...string) (string, error) {
		line := name + " " + strings.Join(args, " ")
		f.calls = append(f.calls, line)
		best, out := -1, ""
		for prefix, ans := range f.answers {
			if strings.Contains(line, prefix) && len(prefix) > best {
				best, out = len(prefix), ans
			}
		}
		for prefix, err := range f.fail {
			if strings.Contains(line, prefix) {
				return "", err
			}
		}
		return out, nil
	}
	streamCmd = func(name string, args ...string) error {
		f.streams = append(f.streams, name+" "+strings.Join(args, " "))
		if f.stream != nil {
			return f.stream()
		}
		return nil
	}
	sleep = func(time.Duration) { f.sleeps++ }
	now = func() time.Time { return time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC) }

	// A clean, pushed branch of the api repository, and a dispatch that prints the run.
	f.answers["remote get-url origin"] = "git@github.com:Drafteame/api.git\n"
	f.answers["rev-parse --abbrev-ref HEAD"] = "feat/live\n"
	f.answers["status --porcelain"] = ""
	f.answers["rev-parse HEAD"] = okSHA + "\n"
	f.answers["ls-remote"] = okSHA + "\trefs/heads/feat/live\n"
	f.answers["draft-deploy status"] = `{"registered":false}`
	f.answers["gh api user"] = "nico\n"
	f.answers["gh workflow run"] = "Created workflow_dispatch event\n" + runURL + "\n"
	return f
}

func (f *fakeEnv) dispatched() []string {
	var out []string
	for _, c := range f.calls {
		if strings.HasPrefix(c, "gh workflow run") {
			out = append(out, c)
		}
	}
	return out
}

func draftDeployDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "deploy.yml"), "deploy:\n  type: draft-deploy\n  envs:\n    SERVICE_NAME: usertracking\n  groups:\n    - usertracking\n")
	// The name in service.pkl is not the one the workflow selects by.
	writeFile(t, filepath.Join(dir, "service.pkl"), "name = \"usertracking-pkl\"\n")
	return dir
}

func TestDeployServiceDispatchesTheWorkflow(t *testing.T) {
	f := newFakeEnv(t)
	dir := draftDeployDir(t)

	res := DeployService(DevEnv, []string{dir}, Options{})
	if len(res) != 1 || res[0].Err != nil {
		t.Fatalf("unexpected result %+v", res)
	}
	if got := f.dispatched(); !reflect.DeepEqual(got, []string{dispatch}) {
		t.Fatalf("dispatch = %v, want exactly %q", got, dispatch)
	}
	if len(f.streams) != 0 {
		t.Fatalf("no watch was asked, got %v", f.streams)
	}
	// The checks look at the service directory.
	if !strings.Contains(f.calls[0], gitPrefix+dir) {
		t.Fatalf("git must run in the service dir: %v", f.calls[0])
	}
}

func TestDeployServiceWatchFollowsTheRun(t *testing.T) {
	f := newFakeEnv(t)
	res := DeployService(DevEnv, []string{draftDeployDir(t)}, Options{Watch: true})
	if res[0].Err != nil {
		t.Fatal(res[0].Err)
	}
	want := []string{"gh run watch 987654 --repo Drafteame/api --exit-status"}
	if !reflect.DeepEqual(f.streams, want) {
		t.Fatalf("watch = %v, want %v", f.streams, want)
	}
}

func TestWatchExitsWithTheCodeOfTheRun(t *testing.T) {
	f := newFakeEnv(t)
	f.stream = func() error { return osexec.Command("sh", "-c", "exit 3").Run() }

	res := DeployService(DevEnv, []string{draftDeployDir(t)}, Options{Watch: true})
	var ee *ExitError
	if !errors.As(res[0].Err, &ee) || ee.Code != 3 {
		t.Fatalf("want an ExitError with code 3, got %v", res[0].Err)
	}
}

// Anything that makes the remote branch differ from the code at hand ends before the dispatch.
func TestDeployServiceRefusesBeforeDispatching(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(f *fakeEnv)
		want    string
	}{
		{"uncommitted changes", func(f *fakeEnv) { f.answers["status --porcelain"] = " M internal/x.go\n" }, "uncommitted"},
		{"branch not pushed", func(f *fakeEnv) { f.answers["ls-remote"] = "" }, "not pushed"},
		{"unpushed commits", func(f *fakeEnv) { f.answers["ls-remote"] = otherSHA + "\trefs/heads/feat/live\n" }, "unpushed"},
		{"detached HEAD", func(f *fakeEnv) { f.answers["rev-parse --abbrev-ref HEAD"] = "HEAD\n" }, "detached"},
		{"another repository", func(f *fakeEnv) { f.answers["remote get-url origin"] = "git@github.com:Drafteame/draft.git\n" }, "Drafteame/api"},
		{"git fails", func(f *fakeEnv) { f.fail["ls-remote"] = errors.New("network down") }, "network down"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeEnv(t)
			tt.prepare(f)
			res := DeployService(DevEnv, []string{draftDeployDir(t)}, Options{Watch: true})
			if res[0].Err == nil || !strings.Contains(res[0].Err.Error(), tt.want) {
				t.Fatalf("err = %v, want it to mention %q", res[0].Err, tt.want)
			}
			if len(f.dispatched()) != 0 || len(f.streams) != 0 {
				t.Fatalf("nothing may be dispatched or watched: %v %v", f.dispatched(), f.streams)
			}
		})
	}
}

func TestDeployServiceRejectsProdWithoutRunningAnything(t *testing.T) {
	f := newFakeEnv(t)
	res := DeployService(ProdEnv, []string{draftDeployDir(t)}, Options{})
	if res[0].Err == nil || !strings.Contains(res[0].Err.Error(), "only by CI") {
		t.Fatalf("prod must be rejected, got %v", res[0].Err)
	}
	if len(f.calls) != 0 {
		t.Fatalf("nothing may run, got %v", f.calls)
	}
}

func TestDeployServiceUnknownTypeRunsNothing(t *testing.T) {
	f := newFakeEnv(t)
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "deploy.yml"), "deploy:\n  type: docker-ecs\n")

	res := DeployService(DevEnv, []string{dir}, Options{})
	if res[0].Err == nil || !strings.Contains(res[0].Err.Error(), "docker-ecs") || len(f.calls) != 0 {
		t.Fatalf("unknown type must fail clearly and run nothing: %v %v", res[0].Err, f.calls)
	}
}

func TestDeployServiceNeedsServiceName(t *testing.T) {
	f := newFakeEnv(t)
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "deploy.yml"), "deploy:\n  type: draft-deploy\n")
	writeFile(t, filepath.Join(dir, "service.pkl"), "name = \"x\"\n")

	res := DeployService(DevEnv, []string{dir}, Options{})
	if res[0].Err == nil || !strings.Contains(res[0].Err.Error(), "SERVICE_NAME") || len(f.calls) != 0 {
		t.Fatalf("a missing SERVICE_NAME must fail before any command: %v %v", res[0].Err, f.calls)
	}
}

func TestDeployFunctionDispatchesTheWorkflowWithTheFunctions(t *testing.T) {
	f := newFakeEnv(t)
	err := DeployFunction(DevEnv, draftDeployDir(t), []string{"fn1", "fn2"}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := f.dispatched(); !reflect.DeepEqual(got, []string{dispatch + " -f functions=fn1,fn2"}) {
		t.Fatalf("dispatch = %v", got)
	}
}

func TestDeployFunctionKeepsTheOtherFlags(t *testing.T) {
	f := newFakeEnv(t)
	opts := Options{Safe: true, Params: DeployParams{Steps: "5,50", DryRun: true}}
	if err := DeployFunction(DevEnv, draftDeployDir(t), []string{"fn"}, opts); err != nil {
		t.Fatal(err)
	}
	want := dispatch + " -f functions=fn -f steps=5,50 -f dry_run=true -f safe_deploy=true"
	if got := f.dispatched(); !reflect.DeepEqual(got, []string{want}) {
		t.Fatalf("dispatch = %v, want %q", got, want)
	}
}

func TestDeployFunctionIsRefusedInProdForDraftDeploy(t *testing.T) {
	f := newFakeEnv(t)
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "deploy.yml"), "deploy:\n  type: draft-deploy\n  envs:\n    SERVICE_NAME: usertracking\n")
	writeFile(t, filepath.Join(dir, "service.pkl"), "amends \"x\"\nname = \"usertracking\"\n")
	err := DeployFunction(ProdEnv, dir, []string{"fn"}, Options{})
	if err == nil || !strings.Contains(err.Error(), "prod") {
		t.Fatalf("prod must stay refused, got %v", err)
	}
	if len(f.calls) != 0 {
		t.Fatalf("nothing may run, got %v", f.calls)
	}
}

// When `gh workflow run` prints no URL the run is found by its run-name, ignoring older runs and other inputs.
func TestFindRunFallsBackToTheRunList(t *testing.T) {
	f := newFakeEnv(t)
	f.answers["draft-deploy status"] = `{"registered":false}`
	f.answers["gh api user"] = "nico\n"
	f.answers["gh workflow run"] = "Created workflow_dispatch event\n"
	f.answers["gh run list"] = `[
	  {"databaseId": 1, "displayTitle": "Manual deploy V3: (dev) usertracking feat/live", "url": "https://github.com/Drafteame/api/actions/runs/1", "createdAt": "2026-12-14T08:00:00Z"},
	  {"databaseId": 2, "displayTitle": "Manual deploy V3: (dev) other feat/live", "url": "https://github.com/Drafteame/api/actions/runs/2", "createdAt": "2026-12-14T10:00:05Z"},
	  {"databaseId": 3, "displayTitle": "Manual deploy V3: (dev) usertracking feat/live", "url": "https://github.com/Drafteame/api/actions/runs/3", "createdAt": "2026-12-14T10:00:07Z"}
	]`
	url, id := findRun("", draftDeployWorkflow, runTitle("dev", "usertracking", "feat/live", DeployParams{}), now())
	if url != "https://github.com/Drafteame/api/actions/runs/3" || id != "3" {
		t.Fatalf("got %q %q", url, id)
	}
}

func TestFindRunGivesUpAfterABoundedWait(t *testing.T) {
	f := newFakeEnv(t)
	f.answers["gh run list"] = "[]"
	if url, _ := findRun("", draftDeployWorkflow, runTitle("dev", "usertracking", "feat/live", DeployParams{}), now()); url != "" {
		t.Fatalf("found %q in an empty list", url)
	}
	if f.sleeps != runLookups-1 {
		t.Fatalf("slept %d times, want %d", f.sleeps, runLookups-1)
	}
}

func TestWatchWithoutAFoundRunIsAnError(t *testing.T) {
	f := newFakeEnv(t)
	f.answers["draft-deploy status"] = `{"registered":false}`
	f.answers["gh api user"] = "nico\n"
	f.answers["gh workflow run"] = ""
	f.answers["gh run list"] = "[]"
	res := DeployService(DevEnv, []string{draftDeployDir(t)}, Options{Watch: true})
	if res[0].Err == nil || len(f.streams) != 0 {
		t.Fatalf("an unfound run cannot be watched: %v %v", res[0].Err, f.streams)
	}
}

// liveJSON is a `draft-deploy status --json` with a live release.
func liveJSON(actor, branch, finished, rolledAt, rolledBy string) string {
	q := func(v string) string {
		if v == "" {
			return "null"
		}
		return `"` + v + `"`
	}
	extra := ""
	if rolledAt != "" {
		extra = `,"rolledBackAt":` + q(rolledAt)
		if rolledBy != "" {
			extra += `,"rolledBackBy":` + q(rolledBy)
		}
	}
	return `{"registered":true,"live":{"actor":` + q(actor) + `,"branch":` + q(branch) + `,"finishedAt":` + q(finished) + extra + `}}`
}

// withSHA adds the commit of the running release to a liveJSON.
func withSHA(status, sha string) string {
	return strings.Replace(status, `"live":{`, `"live":{"releaseSha":"`+sha+`",`, 1)
}

func TestBotActorIsReplacedByThePullRequest(t *testing.T) {
	const sha = "497baad9a4f890345c740b060aa3000456f19983"
	const pulls = "gh api repos/Drafteame/api/commits/" + sha + "/pulls"
	bot := withSHA(liveJSON("aviator-app[bot]", "main", "2026-12-14T09:50:00Z", "2026-12-14T09:55:00Z", ""), sha)
	tests := []struct {
		name   string
		status string
		answer string
		fail   error
		want   string
		noCall bool
	}{
		{"bot with a pull request", bot, "https://github.com/Drafteame/api/pull/13031 ana\n", nil,
			"usertracking in dev is running main (https://github.com/Drafteame/api/pull/13031 by ana), deployed 10 min ago", false},
		{"bot PR by a bot, the requester is named", bot, "https://github.com/Drafteame/api/pull/13035 EzeMilone\n", nil,
			"usertracking in dev is running main (https://github.com/Drafteame/api/pull/13035 by EzeMilone), deployed 10 min ago", false},
		{"bot without a pull request", bot, "null null\n", nil,
			"usertracking in dev is running main from aviator-app[bot], deployed 10 min ago", false},
		{"bot and gh fails", bot, "", errors.New("gh: not logged in"),
			"usertracking in dev is running main from aviator-app[bot], deployed 10 min ago", false},
		{"bot without a sha", liveJSON("aviator-app[bot]", "main", "2026-12-14T09:50:00Z", "2026-12-14T09:55:00Z", ""), "", nil,
			"usertracking in dev is running main from aviator-app[bot], deployed 10 min ago", true},
		{"human actor", withSHA(liveJSON("ana", "feat/other", "2026-12-14T09:50:00Z", "", ""), sha), "https://github.com/Drafteame/api/pull/1 zed\n", nil,
			"usertracking in dev is running feat/other from ana, deployed 10 min ago", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeEnv(t)
			f.answers["draft-deploy status"] = tt.status
			f.answers[pulls] = tt.answer
			if tt.fail != nil {
				f.fail[pulls] = tt.fail
			}
			f.reply = "y"
			res := DeployService(DevEnv, []string{draftDeployDir(t)}, Options{})
			if res[0].Err != nil || len(f.dispatched()) != 1 {
				t.Fatalf("the deploy must never be blocked by this: %v %v", res[0].Err, f.dispatched())
			}
			if len(f.questions) != 1 || !strings.Contains(f.questions[0], tt.want) {
				t.Fatalf("questions = %v, want one with %q", f.questions, tt.want)
			}
			looked := false
			for _, c := range f.calls {
				if strings.HasPrefix(c, pulls) {
					looked = true
				}
			}
			if tt.noCall && looked {
				t.Fatalf("the pull request must not be looked up: %v", f.calls)
			}
		})
	}
}

// The filter runs inside `gh api --jq`; jq reads the same program, so it is tested on sample pulls (skipped without jq).
func TestPullRequestFilterPicksThePersonBehindTheBot(t *testing.T) {
	jq, err := osexec.LookPath("jq")
	if err != nil {
		t.Skip("jq is not installed")
	}
	pull := func(author, body string, assignees ...string) string {
		var as []string
		for _, a := range assignees {
			as = append(as, `{"login":"`+a+`"}`)
		}
		b, _ := json.Marshal(body)
		return `[{"html_url":"https://github.com/Drafteame/api/pull/13035","user":{"login":"` + author + `"},"body":` + string(b) +
			`,"assignees":[` + strings.Join(as, ",") + `]}]`
	}
	const url = "https://github.com/Drafteame/api/pull/13035 "
	tests := []struct {
		name, input, want string
	}{
		{"bot with Solicitado por", pull("drafter-engineer[bot]", "Solicitado por: @EzeMilone\n\n## Description", "carla"), url + "EzeMilone"},
		{"bot with Solicitado por and CRLF", pull("drafter-engineer[bot]", "x\r\nSolicitado por: @EzeMilone\r\n"), url + "EzeMilone"},
		{"bot with an assignee and no line", pull("drafter-engineer[bot]", "no requester here", "carla", "zed"), url + "carla"},
		{"bot with nothing else", pull("drafter-engineer[bot]", ""), url + "drafter-engineer[bot]"},
		{"bot with a null body", `[{"html_url":"https://github.com/Drafteame/api/pull/13035","user":{"login":"x[bot]"},"body":null,"assignees":[]}]`, url + "x[bot]"},
		{"human author", pull("ana", "Solicitado por: @EzeMilone", "carla"), url + "ana"},
		{"no pull request", `[]`, "null null"},
	}
	for _, tt := range tests {
		cmd := osexec.Command(jq, "-r", pullRequestFilter)
		cmd.Stdin = strings.NewReader(tt.input)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: jq: %v: %s", tt.name, err, out)
		}
		if got := strings.TrimSpace(string(out)); got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestSafeAddsSafeDeploy(t *testing.T) {
	f := newFakeEnv(t)
	res := DeployService(DevEnv, []string{draftDeployDir(t)}, Options{Safe: true})
	if res[0].Err != nil {
		t.Fatal(res[0].Err)
	}
	if got := f.dispatched(); !reflect.DeepEqual(got, []string{dispatch + " -f safe_deploy=true"}) {
		t.Fatalf("dispatch = %v", got)
	}
	if strings.Contains(strings.Join(workflowArgs("dev", "b", "s", Options{}), " "), "safe_deploy") {
		t.Fatal("without --safe the input is not sent")
	}
}

func TestSafeIsRefusedForServerless(t *testing.T) {
	f := newFakeEnv(t)
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "serverless.yml"), "service: x\n")
	res := DeployService(DevEnv, []string{dir}, Options{Safe: true})
	if res[0].Err == nil || !strings.Contains(res[0].Err.Error(), "--safe") {
		t.Fatalf("err = %v", res[0].Err)
	}
	if len(f.calls) != 0 {
		t.Fatalf("nothing may run: %v", f.calls)
	}
}

func TestStatusIsReadOnlyForTheDevState(t *testing.T) {
	f := newFakeEnv(t)
	DeployService(DevEnv, []string{draftDeployDir(t)}, Options{})
	want := "draft-deploy status --json --service-name usertracking --stage dev --profile draftea-dev --state-table draft_deploy_state --package-bucket draft-deploy-packages-dev"
	found := false
	for _, c := range f.calls {
		if c == want {
			found = true
		}
	}
	if !found {
		t.Fatalf("status call %q not found in %v", want, f.calls)
	}
}

func TestOverwriteQuestion(t *testing.T) {
	tests := []struct {
		name     string
		status   string
		reply    string
		wantAsk  string // substring of the question; empty = no question
		wantDisp bool
	}{
		{"another actor, recent", liveJSON("ana", "feat/live", "2026-12-14T09:30:00Z", "", ""), "y",
			"usertracking in dev is running feat/live from ana, deployed 30 min ago. Overwrite? [y/N]", true},
		{"another actor, declined", liveJSON("ana", "feat/live", "2026-12-14T09:30:00Z", "", ""), "",
			"Overwrite? [y/N]", false},
		{"my own deploy of this branch", liveJSON("nico", "feat/live", "2026-12-14T09:30:00Z", "", ""), "", "", true},
		{"same actor, another branch", liveJSON("nico", "feat/other", "2026-12-14T09:30:00Z", "", ""), "y",
			"is running feat/other from nico", true},
		{"main by another actor, recent, no rollback", liveJSON("aviator-app[bot]", "main", "2026-12-14T09:50:00Z", "", ""), "", "", true},
		{"main by another actor, rolled back recently", liveJSON("aviator-app[bot]", "main", "2026-12-14T03:00:00Z", "2026-12-14T09:50:00Z", "ana"), "y",
			"usertracking in dev is running main from aviator-app[bot], deployed 420 min ago, rolled back by ana 10 min ago. Overwrite? [y/N]", true},
		{"main rolled back recently, declined", liveJSON("aviator-app[bot]", "main", "2026-12-14T03:00:00Z", "2026-12-14T09:50:00Z", ""), "",
			"rolled back automatically 10 min ago", false},
		{"main, rollback older than 2 hours", liveJSON("aviator-app[bot]", "main", "2026-12-14T03:00:00Z", "2026-12-14T07:00:00Z", "ana"), "", "", true},
		{"another actor but old", liveJSON("ana", "feat/live", "2026-12-14T07:00:00Z", "", ""), "", "", true},
		{"restored release is old but the rollback is recent", liveJSON("nico", "feat/live", "2026-12-14T03:00:00Z", "2026-12-14T09:50:00Z", "ana"), "y",
			"rolled back by ana 10 min ago", true},
		{"rolled back by the run itself", liveJSON("nico", "feat/live", "2026-12-14T03:00:00Z", "2026-12-14T09:50:00Z", ""), "y",
			"rolled back automatically 10 min ago", true},
		{"not registered", `{"registered":false}`, "", "", true},
		{"no live release", `{"registered":true,"live":null}`, "", "", true},
		{"unknown actor and branch", liveJSON("", "", "2026-12-14T09:30:00Z", "", ""), "y",
			"is running an unknown branch from an unknown actor", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeEnv(t)
			f.answers["draft-deploy status"] = tt.status
			f.reply = tt.reply
			res := DeployService(DevEnv, []string{draftDeployDir(t)}, Options{})
			if tt.wantAsk == "" {
				if len(f.questions) != 0 {
					t.Fatalf("no question expected, got %v", f.questions)
				}
			} else if len(f.questions) != 1 || !strings.Contains(f.questions[0], tt.wantAsk) {
				t.Fatalf("questions = %v, want one with %q", f.questions, tt.wantAsk)
			}
			if tt.wantDisp {
				if res[0].Err != nil || len(f.dispatched()) != 1 {
					t.Fatalf("expected a dispatch: %v %v", res[0].Err, f.dispatched())
				}
			} else if !errors.Is(res[0].Err, ErrNotOverwriting) || len(f.dispatched()) != 0 {
				t.Fatalf("expected a refusal without dispatch: %v %v", res[0].Err, f.dispatched())
			}
		})
	}
}

func TestYesSkipsTheStatusAndTheQuestion(t *testing.T) {
	f := newFakeEnv(t)
	f.answers["draft-deploy status"] = liveJSON("ana", "feat/live", "2026-12-14T09:59:00Z", "", "")
	res := DeployService(DevEnv, []string{draftDeployDir(t)}, Options{Yes: true})
	if res[0].Err != nil || len(f.questions) != 0 || len(f.dispatched()) != 1 {
		t.Fatalf("err=%v questions=%v dispatched=%v", res[0].Err, f.questions, f.dispatched())
	}
	for _, c := range f.calls {
		if strings.HasPrefix(c, "draft-deploy") {
			t.Fatalf("--yes must not read the status: %v", c)
		}
	}
}

func TestStatusFailureWarnsAndAsksAnyway(t *testing.T) {
	for _, reply := range []string{"", "y"} {
		f := newFakeEnv(t)
		f.fail["draft-deploy status"] = errors.New("executable file not found")
		f.reply = reply
		res := DeployService(DevEnv, []string{draftDeployDir(t)}, Options{})
		if len(f.questions) != 1 || !strings.Contains(f.questions[0], "Could not read the status") {
			t.Fatalf("questions = %v", f.questions)
		}
		if reply == "y" && (res[0].Err != nil || len(f.dispatched()) != 1) {
			t.Fatalf("yes must dispatch: %v", res[0].Err)
		}
		if reply == "" && (!errors.Is(res[0].Err, ErrNotOverwriting) || len(f.dispatched()) != 0) {
			t.Fatalf("no must not dispatch: %v", res[0].Err)
		}
	}
}
