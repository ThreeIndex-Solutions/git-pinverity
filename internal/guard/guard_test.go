package guard_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ThreeIndex-Solutions/git-pinverity/internal/guard"
)

// newRepo creates an isolated repository that ignores the developer's own Git setup.
func newRepo(t *testing.T) guard.Repo {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, k := range []string{"GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL", "GIT_DIR", "GIT_WORK_TREE"} {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
	// An "ssh" that answers "ssh -G" without reading the developer's SSH config.
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "ssh"), []byte("#!/bin/sh\nfor last; do :; done\necho \"hostname ${last#*@}\"\n"), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	run(t, dir, "init", "-q", "-b", "main")
	run(t, dir, "config", "user.name", "Ada")
	run(t, dir, "config", "user.email", "ada@work.test")
	return guard.Repo{Dir: dir}
}

func run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func commit(t *testing.T, r guard.Repo, extra ...string) string {
	t.Helper()
	run(t, r.Dir, append([]string{"commit", "-q", "--allow-empty", "-m", "change"}, extra...)...)
	return run(t, r.Dir, "rev-parse", "HEAD")
}

var work = &guard.Policy{Version: 1, AllowedEmailDomains: []string{"work.test"}, AllowedRemotes: []string{"github.com/acme/*"}}

func TestParsePolicyFailsClosed(t *testing.T) {
	for name, body := range map[string]string{
		"typo":     `{"version":1,"allowedEmailDomain":["work.test"]}`,
		"version":  `{"version":2}`,
		"trailing": `{"version":1} {}`,
		"domain":   `{"version":1,"allowedEmailDomains":["a@work.test"]}`,
		"pattern":  `{"version":1,"allowedRemotes":["["]}`,
		"empty":    ``,
	} {
		if _, err := guard.ParsePolicy([]byte(body)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestEmailAllowed(t *testing.T) {
	for email, want := range map[string]bool{
		"ada@work.test":      true,
		"ADA@WORK.TEST":      true,
		"ada@evilwork.test":  false,
		"ada@work.test.evil": false,
		"ada@home.test":      false,
		"work.test":          false,
	} {
		if got := work.EmailAllowed(email); got != want {
			t.Errorf("%s: got %v", email, got)
		}
	}
}

func TestRemoteAllowed(t *testing.T) {
	for url, want := range map[string]bool{
		"git@github.com:acme/api.git":           true,
		"ssh://git@github.com:22/acme/api":      true,
		"https://user:pw@github.com/Acme/api":   true,
		"git@github.com:someone/api.git":        false,
		"https://github.com.evil.test/acme/api": false,
		"https://github.com/acme/../other/api":  false,
		"git@github.com:acme/team/api.git":      false,
		"/tmp/local/repo":                       false,
		"file:///tmp/github.com/acme/api":       false,
	} {
		if got := work.RemoteAllowed(url); got != want {
			t.Errorf("%s: got %v", url, got)
		}
	}
}

func TestCheckIdentity(t *testing.T) {
	ctx, r := context.Background(), newRepo(t)
	if _, err := r.CheckIdentity(ctx, guard.Pin{}, nil); !errors.Is(err, guard.ErrNoRules) {
		t.Fatalf("want ErrNoRules, got %v", err)
	}
	if v, err := r.CheckIdentity(ctx, guard.Pin{}, work); err != nil || len(v) != 0 {
		t.Fatalf("%v %v", v, err)
	}
	t.Setenv("GIT_AUTHOR_EMAIL", "ada@home.test")
	if v, err := r.CheckIdentity(ctx, guard.Pin{}, work); err != nil || len(v) != 1 {
		t.Fatalf("an override must be caught: %v %v", v, err)
	}
}

func TestCheckCommitsAndSignatures(t *testing.T) {
	ctx, r := context.Background(), newRepo(t)
	base := commit(t, r)
	commit(t, r, "--author=Ada <ada@home.test>")
	v, n, err := r.CheckCommits(ctx, guard.Pin{}, work, base+"..HEAD")
	if err != nil || n != 1 || len(v) != 1 {
		t.Fatalf("%v %d %v", v, n, err)
	}
	signed := &guard.Policy{Version: 1, RequireSigned: true}
	if v, _, _ := r.CheckCommits(ctx, guard.Pin{}, signed, "HEAD"); len(v) != 2 {
		t.Fatalf("unsigned commits must be reported: %v", v)
	}
}

func TestRevisionCannotInjectOptions(t *testing.T) {
	ctx, r := context.Background(), newRepo(t)
	commit(t, r)
	if _, _, err := r.CheckCommits(ctx, guard.Pin{}, work, "--all"); err == nil {
		t.Fatal("an option must not be accepted as a revision")
	}
	if _, _, err := r.LoadPolicy(ctx, "--all"); err == nil {
		t.Fatal("an option must not be accepted as a policy revision")
	}
}

func TestPolicyComesFromBaseRevision(t *testing.T) {
	ctx, r := context.Background(), newRepo(t)
	file := filepath.Join(r.Dir, guard.PolicyFile)
	os.WriteFile(file, []byte(`{"version":1,"allowedEmailDomains":["work.test"]}`), 0o644)
	run(t, r.Dir, "add", ".")
	base := commit(t, r)
	os.WriteFile(file, []byte(`{"version":1,"allowedEmailDomains":["home.test"]}`), 0o644)
	p, _, err := r.LoadPolicy(ctx, base)
	if err != nil || !p.EmailAllowed("ada@work.test") || p.EmailAllowed("ada@home.test") {
		t.Fatalf("%+v %v", p, err)
	}
}

func TestCheckPush(t *testing.T) {
	ctx, r := context.Background(), newRepo(t)
	sha := commit(t, r)
	zero := strings.Repeat("0", 40)
	refs := "refs/heads/main " + sha + " refs/heads/main " + zero + "\n"
	if v, err := r.CheckPush(ctx, guard.Pin{}, work, "origin", "git@github.com:acme/api.git", refs); err != nil || len(v) != 0 {
		t.Fatalf("%v %v", v, err)
	}
	if v, err := r.CheckPush(ctx, guard.Pin{}, work, "mine", "git@github.com:someone/api.git", refs); err != nil || len(v) != 1 {
		t.Fatalf("wrong destination must be blocked: %v %v", v, err)
	}
}

func TestHooksNeverOverwrite(t *testing.T) {
	ctx, r := context.Background(), newRepo(t)
	existing := filepath.Join(r.Dir, ".git", "hooks", "pre-push")
	os.MkdirAll(filepath.Dir(existing), 0o755)
	os.WriteFile(existing, []byte("#!/bin/sh\nexit 0\n"), 0o755)
	if err := r.InstallHooks(ctx, "/bin/true"); err == nil {
		t.Fatal("must refuse to overwrite")
	}
	if _, err := os.Stat(filepath.Join(r.Dir, ".git", "hooks", "pre-commit")); err == nil {
		t.Fatal("nothing may be written when one hook is taken")
	}
	if err := r.UninstallHooks(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(existing); err != nil {
		t.Fatal("a foreign hook must survive uninstall")
	}
}
