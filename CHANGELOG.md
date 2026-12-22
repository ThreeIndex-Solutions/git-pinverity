# Changelog

## 0.2.1

- The project moved to `github.com/ThreeIndex-Solutions/git-pinverity`. Use the new path with `go install`. Behavior is unchanged.

## 0.2.0

Fixes for problems found in 0.1.0.

- Rules come from committed history, so an uncommitted or deleted policy file no longer switches them off.
- SSH host aliases and `ssh.github.com` are recognized.
- A push checks only commits not yet on any remote, so fork syncs and moving history to a second remote work.
- New optional `allowGitHubWebCommits`. Version 0.1.0 rejects a policy that uses it, so upgrade everyone first.
- Annotated tags are checked, and `verify --range` refuses shallow clones.
- Hooks leave clones with no rules alone, so branches without a policy file can commit.
- `verify` reports the policy source and hook status, and violations suggest a fix.
- Much faster checks on large pushes.
- Release binaries for macOS and Linux.

## 0.1.0

First public release.

- Pin a commit identity to a clone.
- Commit a team policy covering email domains, push destinations and signed commits.
- Block with `pre-commit`, `pre-merge-commit` and `pre-push` hooks.
- Check commit ranges in CI against the base branch policy.
