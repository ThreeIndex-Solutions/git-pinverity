package cli_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ThreeIndex-Solutions/git-pinverity/internal/cli"
)

const teamPolicy = `{"version":1,"allowedEmailDomains":["work.test"],"allowedRemotes":["github.com/acme/*"]}`

var zeroID = strings.Repeat("0", 40)

// fakeSSH puts an "ssh" on PATH that answers "ssh -G" like a user's SSH config.
func fakeSSH(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	script := `#!/bin/sh
for last; do :; done
host=${last#*@}
case "$host" in
  github-work|github.com-work) host=github.com ;;
  github-evil) host=evil.test ;;
esac
echo "user git"
echo "hostname $host"
`
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func git(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func commitAll(t *testing.T, message string, extra ...string) string {
	t.Helper()
	git(t, "add", "-A")
	git(t, append([]string{"commit", "-q", "--allow-empty", "-m", message}, extra...)...)
	return git(t, "rev-parse", "HEAD")
}

func writePolicy(t *testing.T, body string) {
	t.Helper()
	if err := os.WriteFile(".pinverity.json", []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// teamRepo is a repository with a committed team policy.
func teamRepo(t *testing.T) string {
	t.Helper()
	enterRepo(t)
	fakeSSH(t)
	git(t, "symbolic-ref", "HEAD", "refs/heads/main")
	writePolicy(t, teamPolicy)
	return commitAll(t, "policy")
}

func push(t *testing.T, remote, url, ref, id string) (string, int) {
	t.Helper()
	cmd := cli.NewRoot()
	out := new(bytes.Buffer)
	cmd.SetOut(out)
	cmd.SetErr(out)
	cmd.SetIn(strings.NewReader(ref + " " + id + " " + ref + " " + zeroID + "\n"))
	cmd.SetArgs([]string{"hook", "run", "pre-push", remote, url})
	err := cmd.Execute()
	if err != nil {
		out.WriteString(err.Error())
	}
	return out.String(), cli.ExitCode(err)
}

func pushHead(t *testing.T, remote, url string) (string, int) {
	t.Helper()
	return push(t, remote, url, "refs/heads/main", git(t, "rev-parse", "HEAD"))
}

func want(t *testing.T, code int) func(string, int) {
	t.Helper()
	return func(out string, got int) {
		t.Helper()
		if got != code {
			t.Errorf("exit %d, want %d: %s", got, code, out)
		}
	}
}

func TestUncommittedEditCannotLoosenRules(t *testing.T) {
	teamRepo(t)
	writePolicy(t, `{"version":1}`)
	t.Setenv("GIT_AUTHOR_EMAIL", "ada@home.test")
	want(t, 3)(run("hook", "run", "pre-commit"))
}

func TestDeletedPolicyFileKeepsDestinationRule(t *testing.T) {
	teamRepo(t)
	want(t, 0)(run("pin", "--email", "ada@work.test"))
	os.Remove(".pinverity.json")
	want(t, 3)(pushHead(t, "origin", "git@github.com:me/api.git"))
}

func TestBranchWithoutPolicyUsesTheDefaultBranchRules(t *testing.T) {
	enterRepo(t)
	git(t, "symbolic-ref", "HEAD", "refs/heads/main")
	old := commitAll(t, "before the policy")
	writePolicy(t, teamPolicy)
	commitAll(t, "policy")
	git(t, "checkout", "-q", "-b", "old", old)
	want(t, 0)(run("hook", "run", "pre-commit"))
	t.Setenv("GIT_AUTHOR_EMAIL", "ada@home.test")
	want(t, 3)(run("hook", "run", "pre-commit"))
}

func TestHooksAreQuietWhenThereAreNoRules(t *testing.T) {
	enterRepo(t)
	want(t, 0)(run("hook", "run", "pre-commit"))
	want(t, 1)(run("verify"))
}

func TestSSHAliasesResolveToTheRealHost(t *testing.T) {
	teamRepo(t)
	for _, url := range []string{
		"git@github-work:acme/api.git",
		"git@github.com-work:acme/api.git",
		"ssh://git@ssh.github.com:443/acme/api.git",
	} {
		want(t, 0)(pushHead(t, "origin", url))
	}
	want(t, 3)(pushHead(t, "origin", "git@github-evil:acme/api.git"))
}

func TestCommitsFetchedFromAnotherRemoteAreNotRechecked(t *testing.T) {
	teamRepo(t)
	outside := commitAll(t, "upstream work", "--author=Oss <dev@oss.test>")
	git(t, "update-ref", "refs/remotes/upstream/main", outside)
	commitAll(t, "our work")
	want(t, 0)(pushHead(t, "origin", "git@github.com:acme/lib.git"))
}

func TestHistoryAlreadyPublishedCanMoveToASecondRemote(t *testing.T) {
	teamRepo(t)
	old := commitAll(t, "old work", "--author=Old <old@home.test>")
	git(t, "update-ref", "refs/remotes/origin/main", old)
	want(t, 0)(pushHead(t, "mirror", "git@github.com:acme/mirror.git"))
}

func TestGitHubWebCommitsCanBeAllowed(t *testing.T) {
	base := teamRepo(t)
	t.Setenv("GIT_COMMITTER_EMAIL", "noreply@github.com")
	commitAll(t, "merge on the web")
	want(t, 3)(run("verify", "--range", base+"..HEAD", "--policy-ref", base))

	writePolicy(t, `{"version":1,"allowedEmailDomains":["work.test"],"allowGitHubWebCommits":true}`)
	t.Setenv("GIT_COMMITTER_EMAIL", "ada@work.test")
	allowing := commitAll(t, "allow web commits")
	t.Setenv("GIT_COMMITTER_EMAIL", "noreply@github.com")
	commitAll(t, "merge on the web")
	want(t, 0)(run("verify", "--range", allowing+"..HEAD", "--policy-ref", allowing))
}

func TestMissingBasePolicyIsExplained(t *testing.T) {
	enterRepo(t)
	base := commitAll(t, "start")
	writePolicy(t, teamPolicy)
	commitAll(t, "add policy")
	out, code := run("verify", "--range", base+"..HEAD", "--policy-ref", base)
	if code != 1 || !strings.Contains(out, "Merge the policy first") {
		t.Fatal(code, out)
	}
}

func TestAnnotatedTagByOutsiderIsBlocked(t *testing.T) {
	teamRepo(t)
	t.Setenv("GIT_COMMITTER_EMAIL", "ada@home.test")
	git(t, "tag", "-a", "v9", "-m", "release")
	want(t, 3)(push(t, "origin", "git@github.com:acme/api.git", "refs/tags/v9", git(t, "rev-parse", "v9")))
}

func TestShallowCloneRangeIsRefused(t *testing.T) {
	teamRepo(t)
	source, _ := os.Getwd()
	commitAll(t, "more")
	clone := filepath.Join(t.TempDir(), "shallow")
	git(t, "clone", "-q", "--depth", "1", "file://"+source, clone)
	t.Chdir(clone)
	out, code := run("verify", "--range", "HEAD")
	if code != 1 || !strings.Contains(out, "shallow") {
		t.Fatal(code, out)
	}
}

func TestVerifyReportsPolicySourceAndHooks(t *testing.T) {
	teamRepo(t)
	out, _ := run("verify")
	if !strings.Contains(out, "Policy: main") || !strings.Contains(out, "Hooks: not installed") {
		t.Error(out)
	}
	run("hook", "install")
	if out, _ = run("verify"); !strings.Contains(out, "Hooks: active") {
		t.Error(out)
	}
	git(t, "config", "core.hooksPath", ".elsewhere")
	if out, _ = run("verify"); !strings.Contains(out, "Hooks: not detected") {
		t.Error(out)
	}
}

func TestViolationsSayHowToFixThem(t *testing.T) {
	teamRepo(t)
	t.Setenv("GIT_AUTHOR_EMAIL", "ada@home.test")
	if out, _ := run("verify"); !strings.Contains(out, "fix: ") {
		t.Fatal(out)
	}
}
