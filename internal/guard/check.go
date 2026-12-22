package guard

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// ErrNoRules means there is neither a pin nor a team policy to check against.
var ErrNoRules = errors.New("nothing to check against: run 'git pinverity pin' or 'git pinverity init'")

// githubWeb is the committer GitHub records for commits made in its web interface.
const githubWeb = "noreply@github.com"

const (
	fixIdentity = "commit with an allowed address: check git config user.email, the GIT_AUTHOR_EMAIL and GIT_COMMITTER_EMAIL variables, and --author"
	fixCommits  = "rewrite the commits with an allowed identity (for the latest one: git commit --amend --reset-author)"
	fixRemote   = "push to an allowed destination, or change allowedRemotes in " + PolicyFile + " through review"
	fixSigning  = "sign the commits (for the latest one: git commit --amend -S)"
	fixTag      = "delete the tag and create it again with an allowed identity"
)

// Violation is one broken rule.
type Violation struct {
	Subject string
	Message string
	Fix     string
}

func (v Violation) String() string { return v.Subject + ": " + v.Message }

// identity returns the name and email Git would record for "AUTHOR" or "COMMITTER",
// including environment and command line overrides.
func (r Repo) identity(ctx context.Context, role string) (Pin, error) {
	ident, err := r.git(ctx, "var", "GIT_"+role+"_IDENT")
	if err != nil {
		return Pin{}, err
	}
	open := strings.LastIndex(ident, "<")
	if open < 0 || emailOf(ident) == "" {
		return Pin{}, fmt.Errorf("unreadable %s identity", strings.ToLower(role))
	}
	return Pin{Name: strings.TrimSpace(ident[:open]), Email: emailOf(ident)}, nil
}

// CheckIdentity verifies the identity that the next commit would use.
func (r Repo) CheckIdentity(ctx context.Context, pin Pin, policy *Policy) ([]Violation, error) {
	if pin.Email == "" && policy == nil {
		return nil, ErrNoRules
	}
	var out []Violation
	add := func(subject, message string) { out = append(out, Violation{subject, message, fixIdentity}) }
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
			add(subject, fmt.Sprintf("%s does not match the pinned email %s", id.Email, pin.Email))
		}
		if pin.Name != "" && id.Name != pin.Name {
			add(subject, fmt.Sprintf("name %q does not match the pinned name %q", id.Name, pin.Name))
		}
		if policy != nil && !policy.EmailAllowed(id.Email) {
			add(subject, id.Email+" is not allowed by "+PolicyFile)
		}
	}
	return out, nil
}

// CheckCommits verifies the commits in a revision range against the policy.
// Signature checks test that a signature is present, not who made it.
func (r Repo) CheckCommits(ctx context.Context, pin Pin, policy *Policy, revRange string) ([]Violation, int, error) {
	if pin.Email == "" && policy == nil {
		return nil, 0, ErrNoRules
	}
	shallow, err := r.git(ctx, "rev-parse", "--is-shallow-repository")
	if err != nil {
		return nil, 0, err
	}
	if shallow == "true" {
		return nil, 0, errors.New("this is a shallow clone, so commits may be missing: fetch the full history (fetch-depth: 0)")
	}
	// --end-of-options stops user input from being read as a Git option.
	return r.checkList(ctx, pin, policy, "--end-of-options", revRange)
}

// checkList checks the commits that "git rev-list args..." selects.
// Callers must not pass unvalidated user input in an option position.
func (r Repo) checkList(ctx context.Context, pin Pin, policy *Policy, revs ...string) ([]Violation, int, error) {
	list, err := r.git(ctx, append([]string{"--no-replace-objects", "rev-list"}, revs...)...)
	if err != nil {
		return nil, 0, err
	}
	commits, err := r.readObjects(ctx, strings.Fields(list))
	if err != nil {
		return nil, 0, err
	}
	var out []Violation
	for _, c := range commits {
		subject := "commit " + c.id[:min(12, len(c.id))]
		add := func(message, fix string) { out = append(out, Violation{subject, message, fix}) }
		web := policy != nil && policy.AllowGitHubWebCommits && strings.EqualFold(c.committer, githubWeb)
		if pin.Email != "" && !web && !strings.EqualFold(c.committer, pin.Email) {
			add("committer "+c.committer+" does not match the pinned email "+pin.Email, fixCommits)
		}
		if policy == nil {
			continue
		}
		if !policy.IgnoreAuthors && !policy.EmailAllowed(c.author) {
			add("author "+c.author+" is not allowed by "+PolicyFile, fixCommits)
		}
		if !web && !policy.EmailAllowed(c.committer) {
			add("committer "+c.committer+" is not allowed by "+PolicyFile, fixCommits)
		}
		if policy.RequireSigned && !c.signed {
			add("is not signed", fixSigning)
		}
	}
	return out, len(commits), nil
}

// checkTag checks who created an annotated tag, following tags of tags.
func (r Repo) checkTag(ctx context.Context, pin Pin, policy *Policy, ref, id string) ([]Violation, error) {
	var out []Violation
	for depth := 0; depth < 10; depth++ {
		objects, err := r.readObjects(ctx, []string{id})
		if err != nil {
			return nil, err
		}
		tag := objects[0]
		if tag.kind != "tag" {
			return out, nil
		}
		if pin.Email != "" && !strings.EqualFold(tag.committer, pin.Email) {
			out = append(out, Violation{ref, "tagger " + tag.committer + " does not match the pinned email " + pin.Email, fixTag})
		}
		if policy != nil && !policy.EmailAllowed(tag.committer) {
			out = append(out, Violation{ref, "tagger " + tag.committer + " is not allowed by " + PolicyFile, fixTag})
		}
		id = tag.target
	}
	return nil, fmt.Errorf("%s: too many nested tags", ref)
}

// CheckPush applies the rules to a push, using the lines Git gives a pre-push
// hook: "<local ref> <local sha> <remote ref> <remote sha>".
func (r Repo) CheckPush(ctx context.Context, pin Pin, policy *Policy, remote, url, refs string) ([]Violation, error) {
	if pin.Email == "" && policy == nil {
		return nil, ErrNoRules
	}
	var out []Violation
	if policy != nil && len(policy.AllowedRemotes) > 0 {
		target, known, err := destination(ctx, url)
		if err != nil {
			return nil, err
		}
		if !known || !policy.matches(target) {
			shown := "the push URL"
			if known {
				shown = target
			}
			out = append(out, Violation{"remote " + remote, shown + " is not an allowed destination in " + PolicyFile, fixRemote})
		}
	}
	for _, line := range strings.Split(strings.TrimSpace(refs), "\n") {
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 4 {
			return nil, fmt.Errorf("unexpected pre-push input")
		}
		ref, local, old := fields[2], fields[1], fields[3]
		if !isObjectID(local) || !isObjectID(old) {
			return nil, fmt.Errorf("unexpected pre-push input")
		}
		if strings.Trim(local, "0") == "" { // deleting a remote ref
			continue
		}
		found, err := r.checkTag(ctx, pin, policy, ref, local)
		if err != nil {
			return nil, err
		}
		out = append(out, found...)
		// Commits already published on any remote are not checked again.
		revs := []string{local, "--not", "--remotes"}
		if strings.Trim(old, "0") != "" {
			if _, err := r.git(ctx, "cat-file", "-e", old+"^{commit}"); err == nil {
				revs = append(revs, old)
			}
		}
		found, _, err = r.checkList(ctx, pin, policy, revs...)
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
