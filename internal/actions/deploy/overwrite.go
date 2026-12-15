package deploy

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/Drafteame/draft/internal/pkg/log"
)

// recentWindow is how long a deploy or a rollback counts as recent: overwriting it is asked about first.
const recentWindow = 2 * time.Hour

// Where draft-deploy keeps the state of dev, as the CI scripts name it (backend-ci scripts/bash/draft_deploy.sh).
const (
	stateTable          = "draft_deploy_state"
	packageBucketPrefix = "draft-deploy-packages-"
)

// ErrNotOverwriting is the error of a deploy the user declined to run over someone else's recent deploy.
var ErrNotOverwriting = errors.New("not overwriting the running version: nothing was dispatched")

// liveStatus is the part of `draft-deploy status --json` that tells who has the service live.
type liveStatus struct {
	Registered bool `json:"registered"`
	Live       *struct {
		Actor        *string `json:"actor"`
		Branch       *string `json:"branch"`
		ReleaseSHA   *string `json:"releaseSha"`
		FinishedAt   *string `json:"finishedAt"`
		RolledBackAt *string `json:"rolledBackAt"`
		RolledBackBy *string `json:"rolledBackBy"`
	} `json:"live"`
}

// ask prints the question and reads one line from the terminal. Replaced in tests.
var ask = func(question string) (string, error) {
	_, _ = fmt.Fprint(os.Stderr, question+" ")
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && line == "" {
		return "", err
	}
	return line, nil
}

func yes(answer string) bool {
	a := strings.ToLower(strings.TrimSpace(answer))
	return a == "y" || a == "yes"
}

func parseTime(s *string) (time.Time, bool) {
	if s == nil {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, *s)
	return t, err == nil
}

func minutesAgo(t time.Time) int {
	m := int(now().Sub(t) / time.Minute)
	return max(m, 0)
}

// readLive reads, without changing anything, who has the service live in the stage. Only dev and prod have a known package
// bucket; prod is never deployed from here.
func readLive(env EnvConfig, serviceName string) (*liveStatus, error) {
	out, err := runCmd("draft-deploy", "status", "--json", "--service-name", serviceName, "--stage", env.Stage(),
		"--profile", env.Profile, "--state-table", stateTable, "--package-bucket", packageBucketPrefix+env.Stage())
	if err != nil {
		return nil, err
	}
	var st liveStatus
	if err := json.Unmarshal([]byte(out), &st); err != nil {
		return nil, fmt.Errorf("reading the status of %s: %w", serviceName, err)
	}
	return &st, nil
}

// confirmOverwrite asks before a dispatch would replace a version someone else deployed, or one that was rolled back, in the
// last two hours. A release from main does not count as someone else's (only a recent rollback of it does). yes skips the check. When the status cannot be read it warns and asks anyway.
func confirmOverwrite(env EnvConfig, serviceName, branch string, yesFlag bool) error {
	if yesFlag {
		return nil
	}
	stage := env.Stage()

	st, err := readLive(env, serviceName)
	if err != nil {
		log.Warnf("Could not read who has %s live in %s: %v", serviceName, stage, err)
		return decline(ask(fmt.Sprintf("Could not read the status of %s in %s. Overwrite? [y/N]", serviceName, stage)))
	}
	if !st.Registered || st.Live == nil {
		return nil
	}
	live := st.Live

	deployedAt, hasDeploy := parseTime(live.FinishedAt)
	rolledAt, hasRollback := parseTime(live.RolledBackAt)
	last := deployedAt
	if hasRollback && rolledAt.After(last) {
		last = rolledAt
	}
	if (!hasDeploy && !hasRollback) || now().Sub(last) > recentWindow {
		return nil
	}
	recentRollback := hasRollback && now().Sub(rolledAt) <= recentWindow

	me, _ := runCmd("gh", "api", "user", "--jq", ".login")
	me = strings.TrimSpace(me)
	actor, liveBranch := deref(live.Actor), deref(live.Branch)
	// Nothing to ask about the user's own deploy of this branch, or about main (what merges deploy): unless it was
	// rolled back recently, which is always worth knowing. An unknown (empty) branch is not main: it is asked about.
	mine := me != "" && actor == me && liveBranch == branch
	if (mine || liveBranch == "main") && !recentRollback {
		return nil
	}

	what := "an unknown branch"
	if liveBranch != "" {
		what = liveBranch
	}
	who := "from an unknown actor"
	if actor != "" {
		who = "from " + actor
	}
	// A bot (aviator-app[bot] merges everything to main) says nothing about who made the change: name the PR and its author.
	if strings.HasSuffix(actor, "[bot]") {
		if url, author, ok := pullRequestOf(deref(live.ReleaseSHA)); ok {
			who = fmt.Sprintf("(%s by %s)", url, author)
		}
	}
	msg := fmt.Sprintf("%s in %s is running %s %s", serviceName, stage, what, who)
	if hasDeploy {
		msg += fmt.Sprintf(", deployed %d min ago", minutesAgo(deployedAt))
	}
	if recentRollback {
		if by := deref(live.RolledBackBy); by != "" {
			msg += fmt.Sprintf(", rolled back by %s %d min ago", by, minutesAgo(rolledAt))
		} else {
			msg += fmt.Sprintf(", rolled back automatically %d min ago", minutesAgo(rolledAt))
		}
	}
	return decline(ask(msg + ". Overwrite? [y/N]"))
}

// pullRequestFilter picks, from the pulls of a commit, the first one's URL and the person behind it: its author, or, when the
// author is a bot (the Software Factory opens its PRs as drafter-engineer[bot]), the login of the body line
// `Solicitado por: @<login>`, else the first assignee, else the bot. No pull request prints `null null`.
const pullRequestFilter = `.[0] | "\(.html_url) \(if (.user.login // "" | endswith("[bot]")) then ` +
	`((.body // "" | capture("(?m)^Solicitado por:\\s*@(?<l>[A-Za-z0-9-]+)") | .l) // .assignees[0].login // .user.login) ` +
	`else .user.login end)"`

// pullRequestOf finds the pull request of a commit and who is behind it. It is only wording: any failure (gh missing, no
// permission, no PR for the commit, an unexpected answer) is ok=false and the caller keeps the plain text.
func pullRequestOf(sha string) (url, author string, ok bool) {
	if sha == "" {
		return "", "", false
	}
	out, err := runCmd("gh", "api", fmt.Sprintf("repos/%s/commits/%s/pulls", workflowRepo, sha),
		"--jq", pullRequestFilter)
	if err != nil {
		return "", "", false
	}
	fields := strings.Fields(out)
	if len(fields) != 2 || !strings.HasPrefix(fields[0], "https://") {
		return "", "", false
	}
	return fields[0], fields[1], true
}

func decline(answer string, err error) error {
	if err != nil {
		return fmt.Errorf("%w (no answer: %v; pass --yes to skip the question)", ErrNotOverwriting, err)
	}
	if !yes(answer) {
		return ErrNotOverwriting
	}
	return nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
