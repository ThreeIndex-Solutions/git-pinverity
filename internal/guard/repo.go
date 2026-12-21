package guard

import (
	"bytes"
	"context"
	"errors"
	"fmt"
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

func (r Repo) git(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = r.Dir
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(errOut.String()))
	}
	return strings.TrimRight(out.String(), "\n"), nil
}

// config returns a configuration value, or "" when the key is not set.
func (r Repo) config(ctx context.Context, args ...string) (string, error) {
	value, err := r.git(ctx, append([]string{"config"}, args...)...)
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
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

// LoadPolicy reads the team policy from the working tree, or from a Git
// revision when ref is set. It returns nil when there is no policy.
func (r Repo) LoadPolicy(ctx context.Context, ref string) (*Policy, error) {
	if ref != "" {
		sha, err := r.git(ctx, "rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
		if err != nil {
			return nil, err
		}
		data, err := r.git(ctx, "show", sha+":"+PolicyFile)
		if err != nil {
			return nil, fmt.Errorf("no %s at %s: %w", PolicyFile, ref, err)
		}
		return ParsePolicy([]byte(data))
	}
	root, err := r.Root(ctx)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(root, PolicyFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return ParsePolicy(data)
}
