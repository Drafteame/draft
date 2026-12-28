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

const (
	ecsDispatch = "gh workflow run deploy_manual_all.yml --repo Drafteame/api --ref main -f stage=dev -f version=feat/live -f service=vss-writer"
	ecsSSM      = "aws ssm get-parameter --name /ecs/dev/vss-writer/image --profile draftea-dev --region us-east-2 --output json"
	ecsDigest   = "sha256:ccdf4c95a496f4df446b77db6f480ca1308daff13e0cb11f5ac99533557123e7"
	ecsImages   = "aws ecr describe-images --repository-name vss-writer-dev --image-ids imageDigest=" + ecsDigest
	liveSHA     = "3ab1f202d222bab2d1dbadf35c8775f2802c7f9d"
	toMain      = "gh api repos/Drafteame/api/compare/" + liveSHA + "...main"
	toHead      = "gh api repos/Drafteame/api/compare/" + liveSHA + "..." + okSHA
	livePulls   = "gh api repos/Drafteame/api/commits/" + liveSHA + "/pulls"
)

// ecsDeployYml is the deploy.yml of services/vss-writer-sportradar-mx, renamed.
const ecsDeployYml = `schemaVersion: 1

deploy:
  type: ecs-go

  skip:
    prod: true
    feature: true

  envs:
    SERVICE_NAME: vss-writer
    ECR_REPOSITORY: vss-writer-$STAGE

  matrix:
    SERVICE:
      - cluster: vss-$STAGE
        name: vss-writer-$STAGE
`

func ecsServiceDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "deploy.yml"), ecsDeployYml)
	writeFile(t, filepath.Join(dir, "Dockerfile"), "FROM scratch\n")
	return dir
}

// ssmJSON is `aws ssm get-parameter --output json` of an image written at modified.
func ssmJSON(modified string) string {
	return `{"Parameter":{"Name":"/ecs/dev/vss-writer/image","Type":"String",` +
		`"Value":"776658659836.dkr.ecr.us-east-2.amazonaws.com/vss-writer-dev@` + ecsDigest + `",` +
		`"Version":26,"LastModifiedDate":"` + modified + `"}}`
}

// newECSFakeEnv is newFakeEnv with an image deployed 25 minutes ago from a commit that is neither on main nor in the branch.
func newECSFakeEnv(t *testing.T) *fakeEnv {
	t.Helper()
	f := newFakeEnv(t)
	f.answers["gh workflow run"] = "Created workflow_dispatch event\nhttps://github.com/Drafteame/api/actions/runs/555\n"
	f.answers[ecsSSM] = ssmJSON("2026-12-14T06:35:00.000000-03:00")
	f.answers[ecsImages] = `["` + liveSHA + `","sha-` + liveSHA + `"]`
	f.answers[toMain] = "diverged\n"
	f.answers[toHead] = "diverged\n"
	f.answers[livePulls] = "null null\n"
	return f
}

func (f *fakeEnv) ran(prefix string) bool {
	for _, c := range f.calls {
		if strings.HasPrefix(c, prefix) {
			return true
		}
	}
	return false
}

func TestReadECSPlan(t *testing.T) {
	dir := ecsServiceDir(t)
	plan, err := readECSPlan(dir, "dev")
	if err != nil {
		t.Fatal(err)
	}
	want := ecsPlan{ServiceName: "vss-writer", Targets: []ecsTarget{{Cluster: "vss-dev", Name: "vss-writer-dev"}}}
	if !reflect.DeepEqual(plan, want) {
		t.Fatalf("got %+v, want %+v", plan, want)
	}

	for _, stage := range []string{"prod", "feature"} {
		if plan, err := readECSPlan(dir, stage); err != nil || !plan.Skipped {
			t.Fatalf("%s is skipped in deploy.yml: %+v %v", stage, plan, err)
		}
	}

	writeFile(t, filepath.Join(dir, "deploy.yml"), "deploy:\n  type: ecs-go\n  skip:\n    dev: \"true\"\n  envs:\n    SERVICE_NAME: s\n  matrix:\n    SERVICE:\n      - cluster: c-${STAGE}\n        name: s-${STAGE}\n      - cluster: c2-$STAGE\n        name: s2-$STAGE\n")
	plan, err = readECSPlan(dir, "dev")
	if err != nil || !plan.Skipped || len(plan.Targets) != 2 || plan.Targets[0].Name != "s-dev" || plan.Targets[1].Cluster != "c2-dev" {
		t.Fatalf("a string skip and ${STAGE} must be read like CI does: %+v %v", plan, err)
	}

	writeFile(t, filepath.Join(dir, "deploy.yml"), "deploy:\n  type: ecs-go\n  envs:\n    SERVICE_NAME: s\n")
	if _, err := readECSPlan(dir, "dev"); err == nil || !strings.Contains(err.Error(), "matrix.SERVICE") {
		t.Fatalf("a plan without ECS services must be an error, got %v", err)
	}
}

func TestImageParameterDropsTheStageSuffix(t *testing.T) {
	for _, tc := range []struct{ name, want string }{
		{"vss-writer-sportradar-mx-dev", "/ecs/dev/vss-writer-sportradar-mx/image"},
		{"no-suffix", "/ecs/dev/no-suffix/image"},
		{"dev-tools-dev", "/ecs/dev/dev-tools/image"},
	} {
		if got := imageParameter("dev", tc.name); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestDeployServiceDispatchesTheManualRedeployForECS(t *testing.T) {
	f := newECSFakeEnv(t)
	f.answers[ecsSSM] = ssmJSON("2026-12-14T09:00:00Z") // an hour old, but from main
	f.answers[toMain] = "ahead\n"
	dir := ecsServiceDir(t)

	res := DeployService(DevEnv, []string{dir}, Options{})
	if len(res) != 1 || res[0].Err != nil {
		t.Fatalf("unexpected result %+v", res)
	}
	if got := f.dispatched(); !reflect.DeepEqual(got, []string{ecsDispatch}) {
		t.Fatalf("dispatch = %v, want exactly %q", got, ecsDispatch)
	}
	if len(f.questions) != 0 {
		t.Fatalf("what runs is from main: no question, got %v", f.questions)
	}
	if !strings.Contains(f.calls[0], gitPrefix+dir) {
		t.Fatalf("git must run in the service dir: %v", f.calls[0])
	}
}

func TestECSWatchFollowsTheRun(t *testing.T) {
	f := newECSFakeEnv(t)
	res := DeployService(DevEnv, []string{ecsServiceDir(t)}, Options{Watch: true, Yes: true})
	if res[0].Err != nil {
		t.Fatal(res[0].Err)
	}
	if want := []string{"gh run watch 555 --repo Drafteame/api --exit-status"}; !reflect.DeepEqual(f.streams, want) {
		t.Fatalf("watch = %v, want %v", f.streams, want)
	}
}

// Without a URL in the dispatch output the run is found by the run-name of "Manual redeploy (V2)", in that workflow.
func TestECSRunIsFoundByItsRunName(t *testing.T) {
	f := newECSFakeEnv(t)
	f.answers["gh workflow run"] = "Created workflow_dispatch event\n"
	f.answers["gh run list"] = `[
	  {"databaseId": 7, "displayTitle": "Manual redeploy: (dev) vss-writer feat/live", "url": "https://github.com/Drafteame/api/actions/runs/7", "createdAt": "2026-12-14T10:00:03Z"},
	  {"databaseId": 8, "displayTitle": "Manual redeploy: (dev) other feat/live", "url": "https://github.com/Drafteame/api/actions/runs/8", "createdAt": "2026-12-14T10:00:04Z"}
	]`
	res := DeployService(DevEnv, []string{ecsServiceDir(t)}, Options{Watch: true, Yes: true})
	if res[0].Err != nil {
		t.Fatal(res[0].Err)
	}
	if !f.ran("gh run list --repo Drafteame/api --workflow deploy_manual_all.yml") {
		t.Fatalf("the run must be looked up in deploy_manual_all.yml: %v", f.calls)
	}
	if want := []string{"gh run watch 7 --repo Drafteame/api --exit-status"}; !reflect.DeepEqual(f.streams, want) {
		t.Fatalf("watch = %v, want %v", f.streams, want)
	}
}

func TestECSRefusesBeforeDispatching(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(t *testing.T, f *fakeEnv, dir string)
		env     EnvConfig
		opts    Options
		want    string
		noCalls bool // nothing at all may run (not even git)
	}{
		{name: "prod", env: ProdEnv, want: "only by CI", noCalls: true},
		{name: "skipped stage", env: FeatureEnv, want: "deploy.skip.feature", noCalls: true},
		{name: "dry run", env: DevEnv, opts: Options{Params: DeployParams{DryRun: true}}, want: "--dry-run", noCalls: true},
		{name: "safe", env: DevEnv, opts: Options{Safe: true}, want: "--safe", noCalls: true},
		{name: "a draft-deploy parameter", env: DevEnv, opts: Options{Params: DeployParams{Steps: "5"}}, want: "--steps", noCalls: true},
		{name: "functions", env: DevEnv, opts: Options{Params: DeployParams{Functions: []string{"a"}}}, want: "--functions", noCalls: true},
		{name: "no Dockerfile", env: DevEnv, want: "Dockerfile not found", noCalls: true,
			prepare: func(t *testing.T, _ *fakeEnv, dir string) {
				t.Helper()
				if err := os.Remove(filepath.Join(dir, "Dockerfile")); err != nil {
					t.Fatal(err)
				}
			}},
		{name: "no SERVICE_NAME", env: DevEnv, want: "SERVICE_NAME", noCalls: true,
			prepare: func(t *testing.T, _ *fakeEnv, dir string) {
				t.Helper()
				writeFile(t, filepath.Join(dir, "deploy.yml"), "deploy:\n  type: ecs-go\n  matrix:\n    SERVICE:\n      - name: x-$STAGE\n")
			}},
		{name: "uncommitted changes", env: DevEnv, want: "uncommitted",
			prepare: func(_ *testing.T, f *fakeEnv, _ string) { f.answers["status --porcelain"] = " M main.go\n" }},
		{name: "branch not pushed", env: DevEnv, want: "not pushed",
			prepare: func(_ *testing.T, f *fakeEnv, _ string) { f.answers["ls-remote"] = "" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newECSFakeEnv(t)
			dir := ecsServiceDir(t)
			if tt.prepare != nil {
				tt.prepare(t, f, dir)
			}
			res := DeployService(tt.env, []string{dir}, tt.opts)
			if res[0].Err == nil || !strings.Contains(res[0].Err.Error(), tt.want) {
				t.Fatalf("err = %v, want it to mention %q", res[0].Err, tt.want)
			}
			if len(f.dispatched()) != 0 || len(f.streams) != 0 {
				t.Fatalf("nothing may be dispatched: %v %v", f.dispatched(), f.streams)
			}
			if tt.noCalls && len(f.calls) != 0 {
				t.Fatalf("nothing may run, got %v", f.calls)
			}
		})
	}
}

func TestDeployFunctionRefusesECS(t *testing.T) {
	f := newECSFakeEnv(t)
	err := DeployFunction(DevEnv, ecsServiceDir(t), []string{"fn"}, Options{})
	if err == nil || !strings.Contains(err.Error(), "no functions") || !strings.Contains(err.Error(), "draft deploy:dev") {
		t.Fatalf("err = %v", err)
	}
	if len(f.calls) != 0 {
		t.Fatalf("nothing may run, got %v", f.calls)
	}
}

func TestECSOverwriteQuestion(t *testing.T) {
	tests := []struct {
		name     string
		prepare  func(f *fakeEnv)
		reply    string
		wantAsk  string // substring of the question; empty = no question
		wantDisp bool
	}{
		{name: "another branch, recent", reply: "y", wantDisp: true,
			wantAsk: "vss-writer-dev in dev is running commit 3ab1f202, which is neither on main nor in feat/live, deployed 25 min ago. Overwrite? [y/N]"},
		{name: "another branch, declined", reply: "", wantAsk: "Overwrite? [y/N]", wantDisp: false},
		{name: "the pull request is named", reply: "y", wantDisp: true,
			prepare: func(f *fakeEnv) { f.answers[livePulls] = "https://github.com/Drafteame/api/pull/13571 ana\n" },
			wantAsk: "running commit 3ab1f202 (https://github.com/Drafteame/api/pull/13571 by ana), which is neither on main nor in feat/live"},
		{name: "on main", prepare: func(f *fakeEnv) { f.answers[toMain] = "ahead\n" }, wantDisp: true},
		{name: "main itself", prepare: func(f *fakeEnv) { f.answers[toMain] = "identical\n" }, wantDisp: true},
		{name: "an earlier commit of this branch", prepare: func(f *fakeEnv) { f.answers[toHead] = "ahead\n" }, wantDisp: true},
		{name: "the commit being deployed", prepare: func(f *fakeEnv) {
			f.answers[ecsImages] = `["sha-` + okSHA + `"]`
		}, wantDisp: true},
		{name: "older than 2 hours", prepare: func(f *fakeEnv) { f.answers[ecsSSM] = ssmJSON("2026-12-14T07:30:00Z") }, wantDisp: true},
		{name: "epoch timestamps", reply: "y", wantDisp: true, wantAsk: "deployed 25 min ago",
			prepare: func(f *fakeEnv) {
				f.answers[ecsSSM] = strings.Replace(ssmJSON(""), `"LastModifiedDate":""`, `"LastModifiedDate":1797240900.0`, 1)
			}},
		{name: "never deployed", prepare: func(f *fakeEnv) {
			f.fail[ecsSSM] = errors.New("An error occurred (ParameterNotFound) when calling the GetParameter operation")
		}, wantDisp: true},
		{name: "no commit tag", reply: "y", wantDisp: true,
			prepare: func(f *fakeEnv) { f.answers[ecsImages] = `["latest"]` },
			wantAsk: "is running an image without a commit tag (ccdf4c95a496), deployed 25 min ago"},
		{name: "the compare fails", reply: "y", wantDisp: true,
			prepare: func(f *fakeEnv) { f.fail[toMain] = errors.New("gh: not logged in") },
			wantAsk: "which is neither on main nor in feat/live"},
		{name: "SSM cannot be read", reply: "y", wantDisp: true,
			prepare: func(f *fakeEnv) { f.fail[ecsSSM] = errors.New("Token has expired and refresh failed") },
			wantAsk: "Could not read what vss-writer-dev runs in dev. Overwrite? [y/N]"},
		{name: "SSM cannot be read, declined",
			prepare: func(f *fakeEnv) { f.fail[ecsSSM] = errors.New("Token has expired and refresh failed") },
			wantAsk: "Could not read what vss-writer-dev runs in dev", wantDisp: false},
		{name: "ECR cannot be read", reply: "y", wantDisp: true,
			prepare: func(f *fakeEnv) { f.fail[ecsImages] = errors.New("AccessDenied") },
			wantAsk: "Could not read what vss-writer-dev runs in dev"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newECSFakeEnv(t)
			if tt.prepare != nil {
				tt.prepare(f)
			}
			f.reply = tt.reply
			res := DeployService(DevEnv, []string{ecsServiceDir(t)}, Options{})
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
			if f.ran("draft-deploy") {
				t.Fatalf("an ECS service has no draft-deploy state: %v", f.calls)
			}
		})
	}
}

// Every ECS service of the matrix is checked, and the user is asked once about all of them.
func TestECSOverwriteAsksOnceForTheWholeMatrix(t *testing.T) {
	f := newECSFakeEnv(t)
	dir := ecsServiceDir(t)
	writeFile(t, filepath.Join(dir, "deploy.yml"), strings.Replace(ecsDeployYml,
		"        name: vss-writer-$STAGE\n",
		"        name: vss-writer-$STAGE\n      - cluster: vss-$STAGE\n        name: vss-writer-b-$STAGE\n", 1))
	ssmB := strings.Replace(ecsSSM, "/ecs/dev/vss-writer/image", "/ecs/dev/vss-writer-b/image", 1)
	f.answers[ssmB] = ssmJSON("2026-12-14T09:50:00Z")
	f.reply = "y"

	res := DeployService(DevEnv, []string{dir}, Options{})
	if res[0].Err != nil || len(f.dispatched()) != 1 {
		t.Fatalf("expected one dispatch: %v %v", res[0].Err, f.dispatched())
	}
	if len(f.questions) != 1 {
		t.Fatalf("one question for the whole matrix, got %v", f.questions)
	}
	q := f.questions[0]
	if !strings.Contains(q, "vss-writer-dev in dev is running") || !strings.Contains(q, "; vss-writer-b-dev in dev is running") ||
		!strings.Contains(q, "deployed 10 min ago. Overwrite? [y/N]") {
		t.Fatalf("question = %q", q)
	}
}

func TestECSYesSkipsTheCheck(t *testing.T) {
	f := newECSFakeEnv(t)
	res := DeployService(DevEnv, []string{ecsServiceDir(t)}, Options{Yes: true})
	if res[0].Err != nil || len(f.questions) != 0 || len(f.dispatched()) != 1 {
		t.Fatalf("err=%v questions=%v dispatched=%v", res[0].Err, f.questions, f.dispatched())
	}
	if f.ran("aws") {
		t.Fatalf("--yes must not read what runs: %v", f.calls)
	}
}

func TestFindServiceByNameFindsECSServices(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "services/vss/deploy.yml"), ecsDeployYml)
	writeFile(t, filepath.Join(root, "services/vss/Dockerfile"), "FROM scratch\n")
	// Only ECS deploy.yml files count: a Serverless (pkl) service with the same SERVICE_NAME is not an ECS match.
	writeFile(t, filepath.Join(root, "services/sls/deploy.yml"), "deploy:\n  envs:\n    SERVICE_NAME: vss-writer\n")
	writeFile(t, filepath.Join(root, "services/mixed/deploy.yml"), "deploy:\n  type:\n    dev: ecs-go\n    prod: serverless-go\n  envs:\n    SERVICE_NAME: mixed\n")

	got, err := findServiceByName(root, "vss-writer")
	if err != nil {
		t.Fatal(err)
	}
	want := []serviceMatch{{Dir: filepath.Join(root, "services/vss"), Tool: toolECS}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}

	if got, err := findServiceByName(root, "mixed"); err != nil || len(got) != 1 || got[0].Tool != toolECS {
		t.Fatalf("an ecs-go entry of a map by stage counts: %+v %v", got, err)
	}
}

func TestResolveECSServiceByPath(t *testing.T) {
	dir := ecsServiceDir(t)
	svc, err := resolveService(dir, "dev")
	if err != nil {
		t.Fatal(err)
	}
	if svc.Tool != toolECS || svc.Name != "vss-writer" || svc.Dir != dir {
		t.Fatalf("unexpected service %+v", svc)
	}
}

func TestAWSTime(t *testing.T) {
	want := time.Date(2026, 12, 28, 17, 59, 44, 137000000, time.UTC)
	for _, v := range []any{"2026-12-28T14:59:44.137000-03:00", "2026-12-28T17:59:44.137Z", 1798480784.137, "1798480784.137"} {
		got, ok := awsTime(v)
		if !ok || got.Sub(want).Abs() > time.Millisecond {
			t.Errorf("%v: got %v %v", v, got, ok)
		}
	}
	if _, ok := awsTime(nil); ok {
		t.Error("a missing date is not a date")
	}
}

func TestSplitImage(t *testing.T) {
	repo, digest, ok := splitImage("776658659836.dkr.ecr.us-east-2.amazonaws.com/vss-writer-dev@" + ecsDigest)
	if !ok || repo != "vss-writer-dev" || digest != ecsDigest {
		t.Fatalf("got %q %q %v", repo, digest, ok)
	}
	for _, bad := range []string{"", "repo:tag", "registry/repo@", "@sha256:x"} {
		if _, _, ok := splitImage(bad); ok {
			t.Errorf("%q is not an image by digest", bad)
		}
	}
}
