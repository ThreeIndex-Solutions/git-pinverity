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
func (p *Policy) RemoteAllowed(url string) bool {
	if len(p.AllowedRemotes) == 0 {
		return true
	}
	target, ok := NormalizeRemote(url)
	if !ok {
		return false
	}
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

// NormalizeRemote turns SSH and HTTPS remote URLs into "host/owner/repo".
// Local paths and unrecognised forms are rejected.
func NormalizeRemote(url string) (string, bool) {
	rest := strings.TrimSpace(url)
	scheme, after, hasScheme := strings.Cut(rest, "://")
	if hasScheme {
		switch strings.ToLower(scheme) {
		case "ssh", "https", "http", "git", "git+ssh":
		default:
			return "", false
		}
		rest = after
	}
	host, repo, ok := strings.Cut(rest, "/")
	if !hasScheme {
		// scp-like form: [user@]host:owner/repo
		host, repo, ok = strings.Cut(rest, ":")
		if strings.Contains(host, "/") {
			return "", false
		}
	}
	if !ok {
		return "", false
	}
	if at := strings.LastIndex(host, "@"); at >= 0 {
		host = host[at+1:]
	}
	if hasScheme {
		host, _, _ = strings.Cut(host, ":")
	}
	repo = strings.TrimSuffix(strings.Trim(repo, "/"), ".git")
	if len(host) < 2 || repo == "" {
		return "", false
	}
	for _, segment := range strings.Split(repo, "/") {
		if segment == "." || segment == ".." || segment == "" {
			return "", false
		}
	}
	return strings.ToLower(host + "/" + repo), true
}
