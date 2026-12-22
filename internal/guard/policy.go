// Package guard enforces which identity may commit to and push from a repository.
package guard

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
)

// PolicyFile is the team policy committed at the root of a repository.
const PolicyFile = ".pinverity.json"

// Policy describes who may contribute to a repository and where it may be pushed.
type Policy struct {
	Version             int      `json:"version"`
	AllowedEmailDomains []string `json:"allowedEmailDomains,omitempty"`
	AllowedEmails       []string `json:"allowedEmails,omitempty"`
	AllowedRemotes      []string `json:"allowedRemotes,omitempty"`
	RequireSigned       bool     `json:"requireSignedCommits,omitempty"`
	IgnoreAuthors       bool     `json:"ignoreAuthors,omitempty"`
	// AllowGitHubWebCommits accepts commits whose committer is GitHub's web
	// interface, such as merges made there. Authors are still checked.
	AllowGitHubWebCommits bool `json:"allowGitHubWebCommits,omitempty"`
}

// ParsePolicy reads a policy strictly. Unknown or malformed content is an error,
// so a typo can never silently disable a rule.
func ParsePolicy(data []byte) (*Policy, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var p Policy
	if err := dec.Decode(&p); err != nil {
		return nil, fmt.Errorf("invalid %s: %w", PolicyFile, err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("invalid %s: unexpected content after the policy", PolicyFile)
	}
	if p.Version != 1 {
		return nil, fmt.Errorf("invalid %s: unsupported version %d", PolicyFile, p.Version)
	}
	for _, d := range p.AllowedEmailDomains {
		if d == "" || strings.ContainsAny(d, "@ ") {
			return nil, fmt.Errorf("invalid %s: bad email domain %q", PolicyFile, d)
		}
	}
	for _, r := range p.AllowedRemotes {
		if _, err := path.Match(strings.TrimSuffix(r, "/**"), ""); err != nil || r == "" {
			return nil, fmt.Errorf("invalid %s: bad remote pattern %q", PolicyFile, r)
		}
	}
	return &p, nil
}

// EmailAllowed reports whether an address satisfies the policy.
// A policy that lists no addresses or domains places no limit on email.
func (p *Policy) EmailAllowed(email string) bool {
	if len(p.AllowedEmailDomains) == 0 && len(p.AllowedEmails) == 0 {
		return true
	}
	for _, e := range p.AllowedEmails {
		if strings.EqualFold(e, email) {
			return true
		}
	}
	at := strings.LastIndex(email, "@")
	if at <= 0 {
		return false
	}
	for _, d := range p.AllowedEmailDomains {
		if strings.EqualFold(d, email[at+1:]) {
			return true
		}
	}
	return false
}

// RemoteAllowed reports whether a push URL matches an allowed remote pattern.
// It compares the URL as written; CheckPush also resolves SSH host aliases.
func (p *Policy) RemoteAllowed(url string) bool {
	if len(p.AllowedRemotes) == 0 {
		return true
	}
	target, ok := NormalizeRemote(url)
	return ok && p.matches(target)
}

// matches compares a "host/owner/repo" destination with the allowed patterns.
func (p *Policy) matches(target string) bool {
	for _, pattern := range p.AllowedRemotes {
		pattern = strings.ToLower(pattern)
		if prefix, deep := strings.CutSuffix(pattern, "/**"); deep {
			if strings.HasPrefix(target, prefix+"/") {
				return true
			}
			continue
		}
		if match, _ := path.Match(pattern, target); match {
			return true
		}
	}
	return false
}
