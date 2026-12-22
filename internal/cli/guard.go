package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ThreeIndex-Solutions/git-pinverity/internal/guard"
)

const exitBlocked = 3

func report(cmd *cobra.Command, violations []guard.Violation) error {
	if len(violations) == 0 {
		return nil
	}
	w := cmd.ErrOrStderr()
	fmt.Fprintln(w, "git-pinverity: blocked")
	for _, v := range violations {
		fmt.Fprintln(w, "  "+v.String())
	}
	shown := map[string]bool{}
	for _, v := range violations {
		if v.Fix != "" && !shown[v.Fix] {
			shown[v.Fix] = true
			fmt.Fprintln(w, "  fix: "+v.Fix)
		}
	}
	return &ExitError{Code: exitBlocked}
}

func newInitCmd() *cobra.Command {
	policy := guard.Policy{Version: 1}
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Create a team policy (.pinverity.json) for this repository",
		Example: "  git pinverity init --domain example.com --remote 'github.com/example-org/*'\n" +
			"  git pinverity init --domain example.com --require-signed",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if len(policy.AllowedEmailDomains)+len(policy.AllowedEmails)+len(policy.AllowedRemotes) == 0 && !policy.RequireSigned {
				return errors.New("give at least one rule: --domain, --email, --remote or --require-signed")
			}
			data, err := json.MarshalIndent(policy, "", "  ")
			if err != nil {
				return err
			}
			if _, err := guard.ParsePolicy(data); err != nil {
				return err
			}
			root, err := guard.Repo{Dir: "."}.Root(cmd.Context())
			if err != nil {
				return err
			}
			f, err := os.OpenFile(filepath.Join(root, guard.PolicyFile), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
			if errors.Is(err, os.ErrExist) {
				return fmt.Errorf("%s already exists: edit it directly", guard.PolicyFile)
			}
			if err != nil {
				return err
			}
			defer f.Close()
			if _, err := f.Write(append(data, '\n')); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Created %s. Commit and merge it: the hooks read the committed version.\n", guard.PolicyFile)
			return nil
		},
	}
	cmd.Flags().StringSliceVar(&policy.AllowedEmailDomains, "domain", nil, "allowed email domain (repeatable)")
	cmd.Flags().StringSliceVar(&policy.AllowedEmails, "email", nil, "allowed email address (repeatable)")
	cmd.Flags().StringSliceVar(&policy.AllowedRemotes, "remote", nil, "allowed push destination, such as github.com/org/* (repeatable)")
	cmd.Flags().BoolVar(&policy.RequireSigned, "require-signed", false, "require commits to carry a signature")
	return cmd
}

func newPinCmd() *cobra.Command {
	var pin guard.Pin
	cmd := &cobra.Command{
		Use:     "pin",
		Short:   "Pin your commit identity to this clone",
		Example: `  git pinverity pin --name "Ada Lovelace" --email ada@example.com`,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if at := strings.Index(pin.Email, "@"); at <= 0 || at == len(pin.Email)-1 {
				return errors.New("--email must be an email address")
			}
			repo := guard.Repo{Dir: "."}
			policy, _, err := repo.LoadPolicy(cmd.Context(), "")
			if err != nil {
				return err
			}
			if policy != nil && !policy.EmailAllowed(pin.Email) {
				return fmt.Errorf("%s is not allowed by %s", pin.Email, guard.PolicyFile)
			}
			if err := repo.SetPin(cmd.Context(), pin); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Pinned %s to this clone. Run 'git pinverity hook install' to enforce it.\n", pin.Email)
			return nil
		},
	}
	cmd.Flags().StringVar(&pin.Email, "email", "", "commit email")
	cmd.Flags().StringVar(&pin.Name, "name", "", "commit name")
	_ = cmd.MarkFlagRequired("email")
	return cmd
}

func newVerifyCmd() *cobra.Command {
	var revRange, policyRef string
	cmd := &cobra.Command{
		Use:   "verify",
		Short: "Check your identity, or a range of commits, against the rules",
		Example: "  git pinverity verify\n" +
			"  git pinverity verify --range origin/main..HEAD --policy-ref origin/main",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx, repo := cmd.Context(), guard.Repo{Dir: "."}
			policy, source, err := repo.LoadPolicy(ctx, policyRef)
			if err != nil {
				return err
			}
			if revRange != "" {
				if policy == nil {
					return fmt.Errorf("--range needs a team policy (%s)", guard.PolicyFile)
				}
				found, n, err := repo.CheckCommits(ctx, guard.Pin{}, policy, revRange)
				if err != nil {
					return err
				}
				if err := report(cmd, found); err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "OK: %d commit(s) follow the policy.\n", n)
				return nil
			}
			pin, err := repo.LoadPin(ctx)
			if err != nil {
				return err
			}
			hooks, err := repo.HookStatus(ctx)
			if err != nil {
				return err
			}
			if source == "" {
				source = "none"
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Policy: %s\nHooks: %s\n", source, hooks)
			found, err := repo.CheckIdentity(ctx, pin, policy)
			if err != nil {
				return err
			}
			if err := report(cmd, found); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), "OK: your identity follows the rules.")
			return nil
		},
	}
	cmd.Flags().StringVar(&revRange, "range", "", "check the commits in a revision range")
	cmd.Flags().StringVar(&policyRef, "policy-ref", "", "read the policy from this revision (use the base branch in CI)")
	return cmd
}

func newHookCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "hook", Short: "Install or remove the Git hooks that enforce the rules"}
	cmd.AddCommand(&cobra.Command{
		Use:   "install",
		Short: "Block commits and pushes that break the rules",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			binary, err := os.Executable()
			if err != nil {
				return err
			}
			if err := (guard.Repo{Dir: "."}).InstallHooks(cmd.Context(), binary); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), "Installed hooks: "+strings.Join(guard.Hooks, ", "))
			return nil
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "uninstall",
		Short: "Remove the hooks installed by git-pinverity",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return (guard.Repo{Dir: "."}).UninstallHooks(cmd.Context())
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:    "run <name> [args]",
		Short:  "Run a hook (called by Git)",
		Hidden: true,
		Args:   cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, repo := cmd.Context(), guard.Repo{Dir: "."}
			policy, _, err := repo.LoadPolicy(ctx, "")
			if err != nil {
				return err
			}
			pin, err := repo.LoadPin(ctx)
			if err != nil {
				return err
			}
			// A clone with no rules has nothing to enforce.
			if policy == nil && pin.Email == "" {
				return nil
			}
			var found []guard.Violation
			switch args[0] {
			case "pre-commit", "pre-merge-commit":
				found, err = repo.CheckIdentity(ctx, pin, policy)
			case "pre-push":
				if len(args) < 3 {
					return errors.New("pre-push needs the remote name and URL")
				}
				var refs []byte
				if refs, err = io.ReadAll(cmd.InOrStdin()); err != nil {
					return err
				}
				found, err = repo.CheckPush(ctx, pin, policy, args[1], args[2], string(refs))
			default:
				return fmt.Errorf("unknown hook %q", args[0])
			}
			if err != nil {
				return err
			}
			return report(cmd, found)
		},
	})
	return cmd
}
