<img src="assets/logo-symbol.svg" alt="" width="72" />

# git-pinverity

**Stop commits and pushes made with the wrong Git identity.**

A personal email in a client repository. Company code pushed to a personal remote. Unsigned commits in a repository that requires signing. These are easy mistakes to make and awkward to undo once they are in shared history. `git-pinverity` blocks them before they happen.

It is a single binary that runs locally. It has no server and sends nothing anywhere.

## Install

Download a binary for macOS or Linux from the [latest release](https://github.com/ThreeIndex-Solutions/git-pinverity/releases/latest), check it against `SHA256SUMS`, rename it to `git-pinverity`, make it executable and put it on your `PATH`. Only Git is needed to run it.

The macOS binaries are not notarized by Apple, so macOS may block one that was downloaded with a browser. After checking it against `SHA256SUMS`, remove the quarantine flag, or use `go install` below instead:

```bash
xattr -d com.apple.quarantine git-pinverity
```

Or build it with Go 1.27.5 or newer:

```bash
go install github.com/ThreeIndex-Solutions/git-pinverity/cmd/git-pinverity@latest
```

Because the binary is named `git-pinverity`, Git runs it as `git pinverity`.

## Quick start

For one developer:

```bash
git pinverity pin --name "Ada Lovelace" --email ada@example.com
git pinverity hook install
```

For a team, commit the rules to the repository:

```bash
git pinverity init --domain example.com --remote 'github.com/example-org/*'
git add .pinverity.json && git commit -m "Add identity policy"
git pinverity hook install
```

A blocked commit looks like this:

```
git-pinverity: blocked
  author: ada@personal.dev is not allowed by .pinverity.json
  committer: ada@personal.dev is not allowed by .pinverity.json
  fix: commit with an allowed address: check git config user.email, the GIT_AUTHOR_EMAIL and GIT_COMMITTER_EMAIL variables, and --author
```

## Commands

| Command | What it does |
| --- | --- |
| `git pinverity pin` | Pins your name and email to this clone. |
| `git pinverity init` | Creates a team policy, `.pinverity.json`. |
| `git pinverity hook install` | Adds `pre-commit`, `pre-merge-commit` and `pre-push` hooks. Existing hooks are never overwritten. |
| `git pinverity hook uninstall` | Removes only the hooks it added. |
| `git pinverity verify` | Checks your current identity and shows which policy applies and whether the hooks are active. With `--range`, checks commits. |

Exit status is `0` when everything passes, `3` when a rule is broken and `1` on any other error.

## Team policy

```json
{
  "version": 1,
  "allowedEmailDomains": ["example.com"],
  "allowedEmails": ["contractor@partner.dev"],
  "allowedRemotes": ["github.com/example-org/*"],
  "requireSignedCommits": true
}
```

| Field | Meaning |
| --- | --- |
| `allowedEmailDomains`, `allowedEmails` | Who may author and commit. |
| `allowedRemotes` | Where the repository may be pushed. `*` matches one path segment, and a trailing `/**` matches any depth. |
| `requireSignedCommits` | Commits must carry a signature. |
| `ignoreAuthors` | Check only committers. Useful when you accept patches from outside your organization. |
| `allowGitHubWebCommits` | Accept commits whose committer is GitHub's web interface (`noreply@github.com`), such as merges made there. Authors are still checked. |

Unknown fields are rejected, so a typing mistake cannot silently switch a rule off.

Add bot authors, such as Dependabot's `49699333+dependabot[bot]@users.noreply.github.com`, to `allowedEmails`.

## Which rules apply

The hooks read the policy from committed history, so editing the file does not change the rules until the change is committed and merged. The first of these that has a policy wins: `origin/HEAD`, `origin/main`, `origin/master`, local `main`, local `master`, `HEAD`. Before the file has been committed to any of them, the working copy is used. `git pinverity verify` shows which one applies.

A clone with no policy and no pinned identity is left alone by the hooks.

## What a push checks

- **Destination.** SSH host aliases are resolved with `ssh -G`, so they are judged by the host SSH would really connect to. This reads your SSH configuration. `ssh.github.com` counts as `github.com`.
- **Commits.** Only commits that are not yet on any remote you have fetched. Work already published elsewhere, such as upstream commits in a fork, is not checked again.
- **Annotated tags.** The tagger must be allowed.

## Enforce it in CI

Local hooks catch honest mistakes, but anyone can skip them with `--no-verify`. To enforce the policy, run the same check on pull requests. Copy [`examples/identity-check.yml`](examples/identity-check.yml) to `.github/workflows/`, then make the job a required status check.

The example reads the policy from the base branch, so editing `.pinverity.json` in a pull request does not change the rules applied to it. The workflow file is a different matter: a pull request can edit it. Require review from a code owner for `.github/` and `.pinverity.json`.

## What it does not do

- It does not verify who created a signature. It checks that one is present. Use your Git host's signature verification for that.
- It does not check which account an SSH key belongs to.
- Hooks are installed per clone. A new clone is unprotected until you run `git pinverity hook install`.
- With several push URLs, each is checked in turn. An allowed one may already have received the push when a later one is refused.
- A custom SSH configuration passed through `GIT_SSH_COMMAND` or `core.sshCommand` is not consulted when resolving aliases.
- It is not access control. Use branch protection and repository permissions for that.
- It is tested on macOS and Linux. Windows is not supported yet.

## Project status

Early release. The commands listed above are the supported interface. Feedback and bug reports are welcome.

## Contributing and security

See [CONTRIBUTING.md](CONTRIBUTING.md). Report security problems privately as described in [SECURITY.md](SECURITY.md).

## License

[Apache 2.0](LICENSE). Maintained by [ThreeIndex Solutions](https://threeindex.com).

Git is a trademark of the Software Freedom Conservancy. This project is not affiliated with the Git project or with any company of a similar name.
