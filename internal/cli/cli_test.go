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

// enterRepo moves into a new repository that ignores the developer's own Git setup.
func enterRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, k := range []string{"GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL", "GIT_DIR", "GIT_WORK_TREE"} {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
	t.Chdir(dir)
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.name", "Ada"}, {"config", "user.email", "ada@work.test"}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return dir
}

func run(args ...string) (string, int) {
	cmd := cli.NewRoot()
	out := new(bytes.Buffer)
	cmd.SetOut(out)
	cmd.SetErr(out)
	cmd.SetArgs(args)
	err := cmd.Execute()
	if err != nil {
		out.WriteString(err.Error())
	}
	return out.String(), cli.ExitCode(err)
}

func TestInitThenVerify(t *testing.T) {
	dir := enterRepo(t)
	if out, code := run("init", "--domain", "work.test"); code != 0 {
		t.Fatal(out)
	}
	if out, code := run("verify"); code != 0 {
		t.Fatal(out)
	}
	t.Setenv("GIT_AUTHOR_EMAIL", "ada@home.test")
	if out, code := run("verify"); code != 3 || !strings.Contains(out, "ada@home.test") {
		t.Fatal(code, out)
	}
	before, _ := os.ReadFile(filepath.Join(dir, ".pinverity.json"))
	if _, code := run("init", "--domain", "home.test"); code == 0 {
		t.Fatal("init must not overwrite a policy")
	}
	after, _ := os.ReadFile(filepath.Join(dir, ".pinverity.json"))
	if !bytes.Equal(before, after) {
		t.Fatal("policy changed")
	}
}

func TestPinRefusesEmailOutsidePolicy(t *testing.T) {
	enterRepo(t)
	run("init", "--domain", "work.test")
	if out, code := run("pin", "--email", "ada@home.test"); code == 0 {
		t.Fatal(out)
	}
}

func TestVerifyWithoutRulesFails(t *testing.T) {
	enterRepo(t)
	if out, code := run("verify"); code != 1 {
		t.Fatal(code, out)
	}
}
