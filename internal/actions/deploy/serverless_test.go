package deploy

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeShell records the scripts run through the shell seams and answers them by substring.
type fakeShell struct {
	scripts []string
	answers map[string]string
	fail    map[string]error
}

func newFakeShell(t *testing.T) *fakeShell {
	t.Helper()
	f := &fakeShell{answers: map[string]string{}, fail: map[string]error{}}
	origShell, origStream, origAccount, origNow := shell, shellStream, getAccountID, now
	t.Cleanup(func() { shell, shellStream, getAccountID, now = origShell, origStream, origAccount, origNow })

	run := func(script string) (string, error) {
		f.scripts = append(f.scripts, script)
		for sub, err := range f.fail {
			if strings.Contains(script, sub) {
				return "boom", err
			}
		}
		for sub, out := range f.answers {
			if strings.Contains(script, sub) {
				return out, nil
			}
		}
		return "", nil
	}
	shell = run
	shellStream = func(script string) error { _, err := run(script); return err }
	getAccountID = func(string) (string, error) { return "111122223333", nil }
	now = func() time.Time { return time.Date(2026, 12, 14, 10, 30, 5, 0, time.UTC) }
	return f
}

func (f *fakeShell) index(sub string) int {
	for i, s := range f.scripts {
		if strings.Contains(s, sub) {
			return i
		}
	}
	return -1
}

func (f *fakeShell) has(sub string) bool { return f.index(sub) >= 0 }

func slsServiceDir(t *testing.T, files ...string) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "serverless.yml"), "service: sessions\n")
	for _, name := range files {
		writeFile(t, filepath.Join(dir, name), "x")
	}
	return dir
}

func pklServiceDir(t *testing.T, files ...string) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "serverless.pkl"), "x")
	writeFile(t, filepath.Join(dir, "PklProject"), "x")
	for _, name := range files {
		writeFile(t, filepath.Join(dir, name), "x")
	}
	return dir
}

func TestInstallCommand(t *testing.T) {
	cases := []struct {
		name  string
		files []string
		want  string
	}{
		{"pnpm when pnpm-lock.yaml exists", []string{"package.json", "pnpm-lock.yaml"}, "pnpm install"},
		{"npm otherwise", []string{"package.json", "package-lock.json"}, "npm install"},
		{"npm without any lock", []string{"package.json"}, "npm install"},
		{"nothing without package.json", nil, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := installCommand(slsServiceDir(t, c.files...)); got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestDeployServiceYmlInstallsWithPnpmAndRunsNpmDeploy(t *testing.T) {
	f := newFakeShell(t)
	dir := slsServiceDir(t, "package.json", "pnpm-lock.yaml")

	res := DeployService(DevEnv, []string{dir}, Options{})
	if res[0].Err != nil {
		t.Fatal(res[0].Err)
	}
	if len(f.scripts) != 2 {
		t.Fatalf("expected install and deploy, got %v", f.scripts)
	}
	if !strings.HasSuffix(f.scripts[0], "&& pnpm install") {
		t.Fatalf("must install with pnpm: %s", f.scripts[0])
	}
	want := "env STAGE=dev AWS_ACCOUNT=111122223333 SLS_PARAMS=\"--aws-profile=draftea-dev\" SLS_SYNC_SECRETS_DRY=false npm run deploy"
	if !strings.Contains(f.scripts[1], want) {
		t.Fatalf("yml path must keep npm run deploy:\n%s", f.scripts[1])
	}
	if f.has("pkl eval") || f.has("--config") {
		t.Fatalf("serverless.yml must not render pkl: %v", f.scripts)
	}
}

func TestDeployServiceYmlInstallsWithNpm(t *testing.T) {
	f := newFakeShell(t)
	dir := slsServiceDir(t, "package.json", "package-lock.json")

	if res := DeployService(DevEnv, []string{dir}, Options{}); res[0].Err != nil {
		t.Fatal(res[0].Err)
	}
	if !strings.HasSuffix(f.scripts[0], "&& npm install") || f.has("pnpm install") {
		t.Fatalf("must install with npm: %v", f.scripts)
	}
}

func TestDeployServiceYmlKeepsSyncSecretsDryAndFeatureParams(t *testing.T) {
	f := newFakeShell(t)
	dir := slsServiceDir(t, "package.json")

	if res := DeployService(FeatureEnv, []string{dir}, Options{}); res[0].Err != nil {
		t.Fatal(res[0].Err)
	}
	if !f.has(`SLS_PARAMS="--aws-profile=draftea-feature --param=\"stage=feature\""`) {
		t.Fatalf("feature params must be kept: %v", f.scripts)
	}

	f.scripts = nil
	if res := DeployService(ProdEnv, []string{dir}, Options{}); res[0].Err != nil {
		t.Fatal(res[0].Err)
	}
	if !f.has("SLS_SYNC_SECRETS_DRY=true") {
		t.Fatalf("prod must keep SLS_SYNC_SECRETS_DRY=true: %v", f.scripts)
	}
}

func TestDeployServicePklRendersAndDeploysWithConfig(t *testing.T) {
	f := newFakeShell(t)
	dir := pklServiceDir(t, "package.json", "pnpm-lock.yaml")

	res := DeployService(DevEnv, []string{dir}, Options{})
	if res[0].Err != nil {
		t.Fatal(res[0].Err)
	}
	if len(f.scripts) != 3 {
		t.Fatalf("expected install, render and deploy, got %v", f.scripts)
	}
	if !strings.HasSuffix(f.scripts[0], "&& pnpm install") {
		t.Fatalf("must install with pnpm: %s", f.scripts[0])
	}
	if !strings.HasSuffix(f.scripts[1], "env STAGE=dev pkl eval -f json -o serverless.json --project-dir . serverless.pkl") {
		t.Fatalf("must render the pkl for the stage: %s", f.scripts[1])
	}
	want := "env STAGE=dev AWS_ACCOUNT=111122223333 SLS_SYNC_SECRETS_DRY=false ./node_modules/.bin/sls deploy --stage dev --verbose --aws-profile draftea-dev --region us-east-2 --config serverless.json"
	if !strings.HasSuffix(f.scripts[2], want) {
		t.Fatalf("must deploy with --config serverless.json:\n%s", f.scripts[2])
	}
	if f.has("npm run deploy") {
		t.Fatalf("pkl path must call sls directly: %v", f.scripts)
	}
}

func TestDeployServicePklKeepsFeatureParams(t *testing.T) {
	f := newFakeShell(t)
	dir := pklServiceDir(t, "package.json")

	if res := DeployService(FeatureEnv, []string{dir}, Options{}); res[0].Err != nil {
		t.Fatal(res[0].Err)
	}
	if !f.has(`--config serverless.json --param="stage=feature"`) {
		t.Fatalf("feature params must be passed to sls: %v", f.scripts)
	}
}

func TestDeployServicePklStopsWhenRenderFails(t *testing.T) {
	f := newFakeShell(t)
	f.fail["pkl eval"] = errors.New("exit 1")
	dir := pklServiceDir(t, "package.json")

	res := DeployService(DevEnv, []string{dir}, Options{})
	if res[0].Err == nil || !strings.Contains(res[0].Err.Error(), "serverless.pkl") {
		t.Fatalf("a failed render must fail the deploy, got %v", res[0].Err)
	}
	if f.has("sls deploy") {
		t.Fatalf("must not deploy after a failed render: %v", f.scripts)
	}
}

func TestDeployServicePklWithoutPklProjectUsesYml(t *testing.T) {
	f := newFakeShell(t)
	dir := slsServiceDir(t, "package.json", "serverless.pkl")

	if res := DeployService(DevEnv, []string{dir}, Options{}); res[0].Err != nil {
		t.Fatal(res[0].Err)
	}
	if f.has("pkl eval") || !f.has("npm run deploy") {
		t.Fatalf("serverless.pkl needs PklProject to be used: %v", f.scripts)
	}
}

func TestDeployServiceDeployignoreStillSkips(t *testing.T) {
	f := newFakeShell(t)
	dir := pklServiceDir(t, "package.json", ".deployignore")

	if res := DeployService(DevEnv, []string{dir}, Options{}); res[0].Err != nil {
		t.Fatal(res[0].Err)
	}
	if len(f.scripts) != 0 {
		t.Fatalf(".deployignore must skip the service, got %v", f.scripts)
	}
}

// functionDir prepares a Serverless service ready for deploy:func.
func functionDir(t *testing.T, pkl bool) string {
	t.Helper()
	var dir string
	if pkl {
		dir = pklServiceDir(t, "package.json", "pnpm-lock.yaml")
	} else {
		dir = slsServiceDir(t, "package.json", "pnpm-lock.yaml")
	}
	writeFile(t, filepath.Join(dir, "node_modules", ".bin", "sls"), "x")
	writeFile(t, filepath.Join(dir, ".bin", "hello.zip"), "zip")
	return dir
}

func TestDeployFunctionUploadsThroughS3(t *testing.T) {
	f := newFakeShell(t)
	f.answers["describe-stack-resource"] = "sessions-deployment-bucket\n"
	f.answers["publish-version"] = `{"Version":"7"}`
	f.answers["list-aliases"] = `{"Aliases":[{"Name":"live"}]}`
	dir := functionDir(t, false)

	if err := DeployFunction(DevEnv, dir, []string{"hello"}, Options{}); err != nil {
		t.Fatal(err)
	}

	if !f.has("pnpm install") {
		t.Fatalf("must install with pnpm: %v", f.scripts)
	}
	if f.has("--zip-file") {
		t.Fatalf("the zip must not be sent inline: %v", f.scripts)
	}
	steps := []string{
		`--stack-name "sessions-dev" --logical-resource-id ServerlessDeploymentBucket`,
		`aws s3 cp "` + filepath.Join(dir, ".bin", "hello.zip") + `" "s3://sessions-deployment-bucket/manual-deploy/hello/20261214T103005Z.zip"`,
		`update-function-code --function-name "sessions-dev-hello" --s3-bucket "sessions-deployment-bucket" --s3-key "manual-deploy/hello/20261214T103005Z.zip"`,
		`aws s3 rm "s3://sessions-deployment-bucket/manual-deploy/hello/20261214T103005Z.zip"`,
		`wait function-updated --function-name "sessions-dev-hello"`,
		`publish-version --function-name "sessions-dev-hello"`,
		`update-alias --function-name "sessions-dev-hello" --name live --function-version 7`,
	}
	prev := -1
	for _, s := range steps {
		i := f.index(s)
		if i < 0 {
			t.Fatalf("missing step %q in %v", s, f.scripts)
		}
		if i <= prev {
			t.Fatalf("step %q out of order in %v", s, f.scripts)
		}
		prev = i
	}
	if !f.has("sls package --stage dev --verbose --aws-profile draftea-dev") || f.has("--config") {
		t.Fatalf("yml path must package without --config: %v", f.scripts)
	}
}

func TestDeployFunctionRemovesTheObjectWhenTheUpdateFails(t *testing.T) {
	f := newFakeShell(t)
	f.answers["describe-stack-resource"] = "bucket\n"
	f.fail["update-function-code"] = errors.New("exit 255")
	dir := functionDir(t, false)

	err := DeployFunction(DevEnv, dir, []string{"hello"}, Options{})
	if err == nil {
		t.Fatal("a failed update must fail the deploy")
	}
	if !f.has("aws s3 rm") {
		t.Fatalf("the temporary object must be removed anyway: %v", f.scripts)
	}
	if f.has("wait function-updated") || f.has("publish-version") {
		t.Fatalf("must not wait or publish after a failed update: %v", f.scripts)
	}
}

func TestDeployFunctionStopsWhenTheUploadFails(t *testing.T) {
	f := newFakeShell(t)
	f.answers["describe-stack-resource"] = "bucket\n"
	f.fail["aws s3 cp"] = errors.New("exit 1")
	dir := functionDir(t, false)

	if err := DeployFunction(DevEnv, dir, []string{"hello"}, Options{}); err == nil {
		t.Fatal("a failed upload must fail the deploy")
	}
	if f.has("update-function-code") {
		t.Fatalf("must not update the code after a failed upload: %v", f.scripts)
	}
}

func TestDeployFunctionStopsWhenTheBucketCannotBeResolved(t *testing.T) {
	f := newFakeShell(t)
	f.fail["describe-stack-resource"] = errors.New("exit 254")
	dir := functionDir(t, false)

	if err := DeployFunction(DevEnv, dir, []string{"hello"}, Options{}); err == nil {
		t.Fatal("an unresolved bucket must fail the deploy")
	}
	if f.has("aws s3 cp") {
		t.Fatalf("nothing may be uploaded: %v", f.scripts)
	}
}

func TestDeployFunctionPklPackagesWithConfigAndReadsTheServiceFromJSON(t *testing.T) {
	f := newFakeShell(t)
	f.answers["describe-stack-resource"] = "bucket\n"
	f.answers["publish-version"] = `{"Version":"3"}`
	f.answers["list-aliases"] = `{"Aliases":[]}`
	dir := functionDir(t, true)
	// the render is faked: write the file pkl would have produced
	writeFile(t, filepath.Join(dir, "serverless.json"), `{"service": "sessions", "provider": {}}`)

	if err := DeployFunction(DevEnv, dir, []string{"hello"}, Options{}); err != nil {
		t.Fatal(err)
	}
	if !f.has("env STAGE=dev pkl eval -f json -o serverless.json --project-dir . serverless.pkl") {
		t.Fatalf("must render the pkl: %v", f.scripts)
	}
	if !f.has("sls package --stage dev --verbose --aws-profile draftea-dev --config serverless.json") {
		t.Fatalf("must package with --config serverless.json: %v", f.scripts)
	}
	if !f.has(`--function-name "sessions-dev-hello" --s3-bucket`) {
		t.Fatalf("function name must come from serverless.json: %v", f.scripts)
	}
}

func TestDeployFunctionDeployignoreStillSkips(t *testing.T) {
	f := newFakeShell(t)
	dir := functionDir(t, false)
	writeFile(t, filepath.Join(dir, ".deployignore"), "")

	if err := DeployFunction(DevEnv, dir, []string{"hello"}, Options{}); err != nil {
		t.Fatal(err)
	}
	if len(f.scripts) != 0 {
		t.Fatalf(".deployignore must skip the service, got %v", f.scripts)
	}
}
