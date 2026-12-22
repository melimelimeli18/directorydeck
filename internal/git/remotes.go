package git

import (
	"context"
	"errors"
	"net/url"
	"os/exec"
	"sort"
	"strings"
)

// Remotes is what the git config says about remotes and tracked branches.
type Remotes struct {
	Names     []string            // sorted, "origin" first
	URLs      map[string]string   // as configured; may contain credentials, don't show
	Upstreams map[string]Upstream // by local branch name

	pushDefault string
	pushRemote  map[string]string // by local branch name
}

// Upstream is the remote branch a local branch follows.
type Upstream struct{ Remote, Branch string }

// GetRemotes reads the remotes and tracked branches from the git config.
func (p *ShellProvider) GetRemotes(ctx context.Context) (Remotes, error) {
	cmd := exec.CommandContext(ctx, "git", "config", "-z", "--get-regexp", `^(remote|branch)\.`)
	cmd.Dir = p.workDir
	out, err := cmd.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		err = nil // nothing configured
	}
	if err != nil {
		return Remotes{}, err
	}
	return parseRemotes(string(out)), nil
}

func parseRemotes(out string) Remotes {
	r := Remotes{URLs: map[string]string{}, Upstreams: map[string]Upstream{}, pushRemote: map[string]string{}}
	for _, entry := range strings.Split(out, "\x00") {
		k, value, _ := strings.Cut(entry, "\n")
		first, last := strings.Index(k, "."), strings.LastIndex(k, ".")
		if first < 0 {
			continue
		}
		section, name := k[:first], strings.ToLower(k[last+1:])
		if first == last {
			if section == "remote" && name == "pushdefault" {
				r.pushDefault = value
			}
			continue
		}
		sub := k[first+1 : last]
		up := r.Upstreams[sub]
		switch section + "." + name {
		case "remote.url":
			if _, seen := r.URLs[sub]; !seen {
				r.URLs[sub] = value
				r.Names = append(r.Names, sub)
			}
		case "branch.remote":
			up.Remote = value
			r.Upstreams[sub] = up
		case "branch.merge":
			up.Branch = strings.TrimPrefix(value, "refs/heads/")
			r.Upstreams[sub] = up
		case "branch.pushremote":
			r.pushRemote[sub] = value
		}
	}
	for b, up := range r.Upstreams {
		if _, known := r.URLs[up.Remote]; !known || up.Branch == "" {
			delete(r.Upstreams, b) // follows a local branch, or is incomplete
		}
	}
	sort.Slice(r.Names, func(i, j int) bool {
		if a, b := r.Names[i] == "origin", r.Names[j] == "origin"; a != b {
			return a
		}
		return r.Names[i] < r.Names[j]
	})
	return r
}

// WebURL turns a remote URL into the address of the repository's web page.
// Credentials are dropped. It returns "" for local paths and unknown forms.
func WebURL(remote string) string {
	var host, path string
	if strings.Contains(remote, "://") {
		u, err := url.Parse(remote)
		if err != nil {
			return ""
		}
		switch u.Scheme {
		case "https", "http":
			host = u.Host // keeps a custom port
		case "ssh", "git":
			host = u.Hostname()
		}
		path = u.Path
	} else if before, after, ok := strings.Cut(remote, ":"); ok && !strings.ContainsAny(before, `/\`) {
		host, path = before[strings.LastIndex(before, "@")+1:], after // git@host:owner/repo
	}
	path = strings.TrimSuffix(strings.Trim(path, "/"), ".git")
	if !strings.Contains(host, ".") || !strings.Contains(path, "/") {
		return ""
	}
	return (&url.URL{Scheme: "https", Host: host, Path: "/" + path}).String()
}

func commitURL(remote, hash string) string {
	web := WebURL(remote)
	switch {
	case web == "":
		return ""
	case strings.Contains(web, "gitlab"):
		return web + "/-/commit/" + hash
	case strings.Contains(web, "bitbucket"):
		return web + "/commits/" + hash
	}
	return web + "/commit/" + hash
}

// CommitLink returns the web page of a commit. It is "" when the commit isn't
// on a remote with a web page, as far as the last fetch or push knows.
func (p *ShellProvider) CommitLink(ctx context.Context, hash string) (string, error) {
	remotes, err := p.GetRemotes(ctx)
	if err != nil || len(remotes.Names) == 0 {
		return "", err
	}
	cmd := exec.CommandContext(ctx, "git", "--no-optional-locks", "for-each-ref",
		"--format=%(refname)", "--contains", hash, "refs/remotes")
	cmd.Dir = p.workDir
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	refs := strings.Fields(string(out))
	for _, name := range remotes.Names {
		for _, ref := range refs {
			if strings.HasPrefix(ref, "refs/remotes/"+name+"/") {
				if link := commitURL(remotes.URLs[name], hash); link != "" {
					return link, nil
				}
				break
			}
		}
	}
	return "", nil
}

// unpushed returns the commits of local branches and tags that no remote has.
func (p *ShellProvider) unpushed(ctx context.Context, head bool) (map[string]bool, error) {
	args := []string{"--no-optional-locks", "rev-list", "--branches", "--tags"}
	if head {
		args = append(args, "HEAD")
	}
	cmd := exec.CommandContext(ctx, "git", append(args, "--not", "--remotes", "--")...)
	cmd.Dir = p.workDir
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, h := range strings.Fields(string(out)) {
		set[h] = true
	}
	return set, nil
}
