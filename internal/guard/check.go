package guard

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// ErrNoRules means there is neither a pin nor a team policy to check against.
var ErrNoRules = errors.New("nothing to check against: run 'git pinverity pin' or 'git pinverity init'")

// Violation is one broken rule.
type Violation struct {
	Subject string
	Message string
}

func (v Violation) String() string { return v.Subject + ": " + v.Message }

// identity returns the name and email Git would record for "AUTHOR" or "COMMITTER",
// including environment and command line overrides.
func (r Repo) identity(ctx context.Context, role string) (Pin, error) {
	ident, err := r.git(ctx, "var", "GIT_"+role+"_IDENT")
	if err != nil {
		return Pin{}, err
	}
	open, end := strings.LastIndex(ident, "<"), strings.LastIndex(ident, ">")
	if open < 0 || end < open {
		return Pin{}, fmt.Errorf("unreadable %s identity", strings.ToLower(role))
	}
	return Pin{Name: strings.TrimSpace(ident[:open]), Email: ident[open+1 : end]}, nil
}

// CheckIdentity verifies the identity that the next commit would use.
func (r Repo) CheckIdentity(ctx context.Context, pin Pin, policy *Policy) ([]Violation, error) {
	if pin.Email == "" && policy == nil {
		return nil, ErrNoRules
	}
	var out []Violation
	for _, role := range []string{"AUTHOR", "COMMITTER"} {
		if role == "AUTHOR" && policy != nil && policy.IgnoreAuthors {
			continue
		}
		id, err := r.identity(ctx, role)
		if err != nil {
			return nil, err
		}
		subject := strings.ToLower(role)
		if pin.Email != "" && !strings.EqualFold(id.Email, pin.Email) {
			out = append(out, Violation{subject, fmt.Sprintf("%s does not match the pinned email %s", id.Email, pin.Email)})
		}
		if pin.Name != "" && id.Name != pin.Name {
			out = append(out, Violation{subject, fmt.Sprintf("name %q does not match the pinned name %q", id.Name, pin.Name)})
		}
		if policy != nil && !policy.EmailAllowed(id.Email) {
			out = append(out, Violation{subject, id.Email + " is not allowed by " + PolicyFile})
		}
	}
	return out, nil
}

// CheckCommits verifies existing commits selected by revision arguments.
// Signature checks test that a signature is present, not who made it.
func (r Repo) CheckCommits(ctx context.Context, pin Pin, policy *Policy, revRange string) ([]Violation, int, error) {
	if pin.Email == "" && policy == nil {
		return nil, 0, ErrNoRules
	}
	// --end-of-options stops user input from being read as a Git option.
	return r.checkList(ctx, pin, policy, "--end-of-options", revRange)
}

// checkList checks the commits that "git rev-list args..." selects.
// Callers must not pass unvalidated user input in an option position.
func (r Repo) checkList(ctx context.Context, pin Pin, policy *Policy, revs ...string) ([]Violation, int, error) {
	args := append([]string{"rev-list"}, revs...)
	list, err := r.git(ctx, args...)
	if err != nil {
		return nil, 0, err
	}
	var out []Violation
	shas := strings.Fields(list)
	for _, sha := range shas {
		line, err := r.git(ctx, "show", "-s", "--no-show-signature", "--format=%ae%x00%ce", sha)
		if err != nil {
			return nil, 0, err
		}
		author, committer, ok := strings.Cut(line, "\x00")
		if !ok {
			return nil, 0, fmt.Errorf("unreadable commit %s", sha)
		}
		subject := "commit " + sha[:min(12, len(sha))]
		if pin.Email != "" && !strings.EqualFold(committer, pin.Email) {
			out = append(out, Violation{subject, "committer " + committer + " does not match the pinned email " + pin.Email})
		}
		if policy == nil {
			continue
		}
		if !policy.IgnoreAuthors && !policy.EmailAllowed(author) {
			out = append(out, Violation{subject, "author " + author + " is not allowed by " + PolicyFile})
		}
		if !policy.EmailAllowed(committer) {
			out = append(out, Violation{subject, "committer " + committer + " is not allowed by " + PolicyFile})
		}
		if policy.RequireSigned {
			raw, err := r.git(ctx, "cat-file", "commit", sha)
			if err != nil {
				return nil, 0, err
			}
			header, _, _ := strings.Cut(raw, "\n\n")
			if !strings.Contains(header, "\ngpgsig") {
				out = append(out, Violation{subject, "is not signed"})
			}
		}
	}
	return out, len(shas), nil
}

// CheckPush applies the rules to a push, using the lines Git gives a pre-push
// hook: "<local ref> <local sha> <remote ref> <remote sha>".
func (r Repo) CheckPush(ctx context.Context, pin Pin, policy *Policy, remote, url, refs string) ([]Violation, error) {
	if pin.Email == "" && policy == nil {
		return nil, ErrNoRules
	}
	var out []Violation
	if policy != nil && !policy.RemoteAllowed(url) {
		shown := "the push URL"
		if normalized, ok := NormalizeRemote(url); ok {
			shown = normalized
		}
		out = append(out, Violation{"remote " + remote, shown + " is not an allowed destination in " + PolicyFile})
	}
	for _, line := range strings.Split(strings.TrimSpace(refs), "\n") {
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 4 {
			return nil, fmt.Errorf("unexpected pre-push input")
		}
		local, old := fields[1], fields[3]
		if !isObjectID(local) || !isObjectID(old) {
			return nil, fmt.Errorf("unexpected pre-push input")
		}
		if strings.Trim(local, "0") == "" { // deleting a remote ref
			continue
		}
		// Only commits the remote does not already have are checked.
		revs := []string{local, "--not", "--remotes=" + remote}
		if strings.Trim(old, "0") != "" {
			if _, err := r.git(ctx, "cat-file", "-e", old+"^{commit}"); err == nil {
				revs = append(revs, old)
			}
		}
		found, _, err := r.checkList(ctx, pin, policy, revs...)
		if err != nil {
			return nil, err
		}
		out = append(out, found...)
	}
	return out, nil
}

func isObjectID(s string) bool {
	return (len(s) == 40 || len(s) == 64) && strings.Trim(s, "0123456789abcdef") == ""
}
