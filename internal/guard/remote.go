package guard

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
)

type remoteURL struct {
	ssh              bool
	user, host, port string
	repo             string
}

func parseRemote(url string) (remoteURL, bool) {
	rest := strings.TrimSpace(url)
	var u remoteURL
	scheme, after, hasScheme := strings.Cut(rest, "://")
	if hasScheme {
		switch strings.ToLower(scheme) {
		case "ssh", "git+ssh":
			u.ssh = true
		case "https", "http", "git":
		default:
			return u, false
		}
		rest = after
	}
	host, repo, ok := strings.Cut(rest, "/")
	if !hasScheme {
		// scp-like form: [user@]host:owner/repo
		u.ssh = true
		host, repo, ok = strings.Cut(rest, ":")
		if strings.Contains(host, "/") {
			return u, false
		}
	}
	if !ok {
		return u, false
	}
	if at := strings.LastIndex(host, "@"); at >= 0 {
		u.user, host = host[:at], host[at+1:]
	}
	if hasScheme {
		host, u.port, _ = strings.Cut(host, ":")
	}
	repo = strings.TrimSuffix(strings.Trim(repo, "/"), ".git")
	if len(host) < 2 || repo == "" {
		return u, false
	}
	for _, segment := range strings.Split(repo, "/") {
		if segment == "." || segment == ".." || segment == "" {
			return u, false
		}
	}
	u.host, u.repo = host, repo
	return u, true
}

// NormalizeRemote turns SSH and HTTPS remote URLs into "host/owner/repo".
// Local paths and unrecognised forms are rejected.
func NormalizeRemote(url string) (string, bool) {
	u, ok := parseRemote(url)
	if !ok {
		return "", false
	}
	return strings.ToLower(u.host + "/" + u.repo), true
}

// sameService maps the hosts that providers offer for SSH over port 443.
var sameService = map[string]string{
	"ssh.github.com":       "github.com",
	"altssh.gitlab.com":    "gitlab.com",
	"altssh.bitbucket.org": "bitbucket.org",
}

var sshName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*$`)

// destination is NormalizeRemote with SSH host aliases resolved the way SSH
// itself would resolve them, using "ssh -G".
func destination(ctx context.Context, url string) (string, bool, error) {
	u, ok := parseRemote(url)
	if !ok {
		return "", false, nil
	}
	host := u.host
	if u.ssh {
		if !sshName.MatchString(u.host) || (u.user != "" && !sshName.MatchString(u.user)) {
			return "", false, nil
		}
		args := []string{"-G"}
		if u.port != "" {
			args = append(args, "-p", u.port)
		}
		target := u.host
		if u.user != "" {
			target = u.user + "@" + u.host
		}
		out, err := exec.CommandContext(ctx, "ssh", append(args, target)...).Output()
		if err != nil {
			return "", false, fmt.Errorf("could not resolve SSH host %q: %w", u.host, err)
		}
		for _, line := range strings.Split(string(out), "\n") {
			if name, found := strings.CutPrefix(line, "hostname "); found {
				host = strings.TrimSpace(name)
			}
		}
	}
	host = strings.ToLower(host)
	if same, found := sameService[host]; found {
		host = same
	}
	return host + "/" + strings.ToLower(u.repo), true, nil
}
