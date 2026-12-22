package guard

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Repo runs a fixed set of Git commands inside one working tree.
// Arguments are passed directly to Git; no shell is involved.
type Repo struct {
	Dir string
}

func (r Repo) run(ctx context.Context, stdin io.Reader, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = r.Dir
	cmd.Stdin = stdin
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		name := args[0]
		for _, arg := range args {
			if !strings.HasPrefix(arg, "-") {
				name = arg
				break
			}
		}
		return nil, fmt.Errorf("git %s: %w: %s", name, err, strings.TrimSpace(errOut.String()))
	}
	return out.Bytes(), nil
}

func (r Repo) git(ctx context.Context, args ...string) (string, error) {
	out, err := r.run(ctx, nil, args...)
	return strings.TrimRight(string(out), "\n"), err
}

// exitedWith reports whether a Git command finished with the given status.
func exitedWith(err error, code int) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == code
}

// config returns a configuration value, or "" when the key is not set.
func (r Repo) config(ctx context.Context, args ...string) (string, error) {
	value, err := r.git(ctx, append([]string{"config"}, args...)...)
	if exitedWith(err, 1) {
		return "", nil
	}
	return value, err
}

// Root returns the top directory of the working tree.
func (r Repo) Root(ctx context.Context) (string, error) {
	return r.git(ctx, "rev-parse", "--show-toplevel")
}

// Pin is the identity a developer pinned to their own clone.
type Pin struct {
	Name  string
	Email string
}

// LoadPin reads the pin from the repository's local configuration only.
func (r Repo) LoadPin(ctx context.Context) (Pin, error) {
	name, err := r.config(ctx, "--local", "--get", "pinverity.name")
	if err != nil {
		return Pin{}, err
	}
	email, err := r.config(ctx, "--local", "--get", "pinverity.email")
	return Pin{Name: name, Email: email}, err
}

// SetPin records the pin and makes it the repository's commit identity.
func (r Repo) SetPin(ctx context.Context, pin Pin) error {
	values := [][2]string{{"pinverity.email", pin.Email}, {"user.email", pin.Email}}
	if pin.Name != "" {
		values = append(values, [2]string{"pinverity.name", pin.Name}, [2]string{"user.name", pin.Name})
	}
	for _, kv := range values {
		if _, err := r.git(ctx, "config", "--local", "--replace-all", kv[0], kv[1]); err != nil {
			return err
		}
	}
	return nil
}

// trustedRefs are the committed places a policy is read from, most trusted first.
var trustedRefs = []string{
	"refs/remotes/origin/HEAD",
	"refs/remotes/origin/main",
	"refs/remotes/origin/master",
	"refs/heads/main",
	"refs/heads/master",
	"HEAD",
}

// commitID resolves a revision to a commit, or returns "" when it does not exist.
func (r Repo) commitID(ctx context.Context, rev string) (string, error) {
	sha, err := r.git(ctx, "rev-parse", "--verify", "--quiet", "--end-of-options", rev+"^{commit}")
	if exitedWith(err, 1) {
		return "", nil
	}
	return sha, err
}

// policyAt returns the policy committed at sha, or nil when it has none.
func (r Repo) policyAt(ctx context.Context, sha string) (*Policy, error) {
	object := sha + ":" + PolicyFile
	if _, err := r.git(ctx, "cat-file", "-e", object); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return nil, nil
		}
		return nil, err
	}
	data, err := r.run(ctx, nil, "cat-file", "blob", object)
	if err != nil {
		return nil, err
	}
	return ParsePolicy(data)
}

// LoadPolicy returns the team policy and where it was read from.
//
// With a ref, the policy must exist at that revision. Without one it comes from
// committed history, so that editing the file does not change the rules. The
// working tree is used only while the policy has not been committed anywhere
// that is trusted. It returns a nil policy when there is none.
func (r Repo) LoadPolicy(ctx context.Context, ref string) (*Policy, string, error) {
	if ref != "" {
		sha, err := r.commitID(ctx, ref)
		if err != nil {
			return nil, "", err
		}
		if sha == "" {
			return nil, "", fmt.Errorf("unknown revision %q", ref)
		}
		policy, err := r.policyAt(ctx, sha)
		if err != nil {
			return nil, "", err
		}
		if policy == nil {
			return nil, "", fmt.Errorf("there is no %s at %s. Merge the policy first, then require this check", PolicyFile, ref)
		}
		return policy, ref, nil
	}
	// Ask Git about every trusted location in one process.
	var query strings.Builder
	for _, ref := range trustedRefs {
		query.WriteString(ref + ":" + PolicyFile + "\n")
	}
	out, err := r.run(ctx, strings.NewReader(query.String()), "cat-file", "--batch-check")
	if err != nil {
		return nil, "", err
	}
	for i, line := range strings.Split(strings.TrimSuffix(string(out), "\n"), "\n") {
		fields := strings.Fields(line)
		if i >= len(trustedRefs) || len(fields) != 3 || fields[1] != "blob" {
			continue
		}
		name := strings.TrimPrefix(strings.TrimPrefix(trustedRefs[i], "refs/remotes/"), "refs/heads/")
		data, err := r.run(ctx, nil, "cat-file", "blob", fields[0])
		if err != nil {
			return nil, "", err
		}
		policy, err := ParsePolicy(data)
		if err != nil {
			return nil, "", fmt.Errorf("at %s: %w", name, err)
		}
		return policy, name, nil
	}
	root, err := r.Root(ctx)
	if err != nil {
		return nil, "", err
	}
	data, err := os.ReadFile(filepath.Join(root, PolicyFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	policy, err := ParsePolicy(data)
	return policy, "working tree (not committed yet)", err
}
