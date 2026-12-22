<img src="assets/logo-symbol.svg" alt="" width="72" />

# git-pinverity

**Stop commits and pushes made with the wrong Git identity.**

A personal email in a client repository. Company code pushed to a personal remote. Unsigned commits in a repository that requires signing. These are easy mistakes to make and awkward to undo once they are in shared history. `git-pinverity` blocks them before they happen.

It is a single binary, it runs locally, and it makes no network calls.

## Install

Requires Git and Go 1.27.5 or newer.

```bash
go install github.com/threeindex/git-pinverity/cmd/git-pinverity@latest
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
```

## Commands

| Command | What it does |
| --- | --- |
| `git pinverity pin` | Pins your name and email to this clone. |
| `git pinverity init` | Creates a team policy, `.pinverity.json`. |
| `git pinverity hook install` | Adds `pre-commit`, `pre-merge-commit` and `pre-push` hooks. Existing hooks are never overwritten. |
| `git pinverity hook uninstall` | Removes only the hooks it added. |
| `git pinverity verify` | Checks your current identity, or a range of commits with `--range`. |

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

Unknown fields are rejected, so a typing mistake cannot silently switch a rule off.

## Enforce it in CI

Local hooks catch honest mistakes, but anyone can skip them with `--no-verify`. To enforce the policy, run the same check on pull requests. Copy [`examples/identity-check.yml`](examples/identity-check.yml) to `.github/workflows/`, then make the job a required status check.

The example reads the policy from the base branch, so editing `.pinverity.json` in a pull request does not change the rules applied to it. The workflow file is a different matter: a pull request can edit it. Require review from a code owner for `.github/` and `.pinverity.json`.

## Known limitations in 0.1.0

This is a pre-release. Fixes for the following are in progress.

- Local hooks read `.pinverity.json` from the working tree, so an uncommitted edit changes the rules they apply.
- SSH host aliases such as `git@github-work:org/repo`, and `ssh.github.com`, are refused as unknown destinations.
- Syncing commits from another project into a fork, or pushing existing history to a second remote, can be refused.
- In CI, commits created by GitHub's web interface are refused unless their addresses are listed in `allowedEmails`.
- On a branch without a policy file and with no pinned identity, the hooks refuse every commit.
- Annotated tags are not checked, and large first pushes are slow.

## What it does not do

- It does not verify who created a signature. It checks that one is present. Use your Git host's signature verification for that.
- It does not check which account an SSH key belongs to.
- It is not access control. Use branch protection and repository permissions for that.
- It is tested on macOS and Linux. Windows is not supported yet.

## Project status

Early release. The commands listed above are the supported interface. Feedback and bug reports are welcome.

## Contributing and security

See [CONTRIBUTING.md](CONTRIBUTING.md). Report security problems privately as described in [SECURITY.md](SECURITY.md).

## License

[Apache 2.0](LICENSE). Maintained by [ThreeIndex Solutions](https://threeindex.com).

Git is a trademark of the Software Freedom Conservancy. This project is not affiliated with the Git project or with any company of a similar name.
