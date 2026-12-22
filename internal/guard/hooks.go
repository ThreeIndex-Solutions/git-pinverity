package guard

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const hookMarker = "# Installed by git-pinverity."

// Hooks are the Git hooks that git-pinverity manages.
var Hooks = []string{"pre-commit", "pre-merge-commit", "pre-push"}

func (r Repo) hookDir(ctx context.Context) (string, error) {
	custom, err := r.config(ctx, "--get", "core.hooksPath")
	if err != nil {
		return "", err
	}
	if custom != "" {
		return "", fmt.Errorf("core.hooksPath is set to %q: call 'git pinverity hook run <name>' from your own hooks", custom)
	}
	dir, err := r.git(ctx, "rev-parse", "--git-path", "hooks")
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(r.Dir, dir)
	}
	return dir, nil
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func ours(path string) (exists, managed bool, err error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	return true, strings.Contains(string(data), hookMarker), nil
}

// InstallHooks writes the hooks. It never overwrites a hook it did not create,
// and writes nothing if any of them is taken.
func (r Repo) InstallHooks(ctx context.Context, binary string) error {
	dir, err := r.hookDir(ctx)
	if err != nil {
		return err
	}
	for _, name := range Hooks {
		exists, managed, err := ours(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		if exists && !managed {
			return fmt.Errorf("a %s hook already exists: add 'git pinverity hook run %s \"$@\"' to it instead", name, name)
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, name := range Hooks {
		script := fmt.Sprintf("#!/bin/sh\n%s\nexec %s hook run %s \"$@\"\n", hookMarker, shellQuote(binary), name)
		target := filepath.Join(dir, name)
		if err := os.WriteFile(target, []byte(script), 0o755); err != nil {
			return err
		}
		if err := os.Chmod(target, 0o755); err != nil {
			return err
		}
	}
	return nil
}

// UninstallHooks removes only the hooks that git-pinverity created.
func (r Repo) UninstallHooks(ctx context.Context) error {
	dir, err := r.hookDir(ctx)
	if err != nil {
		return err
	}
	for _, name := range Hooks {
		target := filepath.Join(dir, name)
		_, managed, err := ours(target)
		if err != nil {
			return err
		}
		if managed {
			if err := os.Remove(target); err != nil {
				return err
			}
		}
	}
	return nil
}

// HookStatus describes whether the installed hooks will be run by Git.
func (r Repo) HookStatus(ctx context.Context) (string, error) {
	custom, err := r.config(ctx, "--get", "core.hooksPath")
	if err != nil {
		return "", err
	}
	if custom != "" {
		return fmt.Sprintf("not detected (core.hooksPath is %q; if your own hooks call git-pinverity, this cannot confirm it)", custom), nil
	}
	dir, err := r.hookDir(ctx)
	if err != nil {
		return "", err
	}
	var missing []string
	for _, name := range Hooks {
		_, managed, err := ours(filepath.Join(dir, name))
		if err != nil {
			return "", err
		}
		if !managed {
			missing = append(missing, name)
		}
	}
	switch len(missing) {
	case 0:
		return "active", nil
	case len(Hooks):
		return "not installed (run 'git pinverity hook install')", nil
	default:
		return "partly installed, missing " + strings.Join(missing, ", "), nil
	}
}
