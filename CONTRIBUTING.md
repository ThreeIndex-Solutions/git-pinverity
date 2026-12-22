# Contributing

Bug reports, ideas and pull requests are welcome.

## Setup

Requires Go 1.27.5 or newer and Git.

```bash
git clone https://github.com/ThreeIndex-Solutions/git-pinverity.git
cd git-pinverity
make test
```

## Before you open a pull request

```bash
make check
```

This runs formatting, vet and the tests.

- Keep each pull request focused on one change.
- Add a test for any behavior you change. Tests must use temporary directories and never read or write your real Git or SSH configuration.
- Call Git with explicit arguments. Never build a shell command from user input.
- By contributing you agree that your work is released under the Apache 2.0 license.
