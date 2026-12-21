// Package search finds text inside the files of a project.
//
// In a git repository it uses `git grep`, so .gitignore is respected and
// untracked files are included. Elsewhere it walks the folder itself and
// skips the usual heavy folders (node_modules, vendor, build output, …).
//
// Matching is a case-insensitive literal match: what you type is what is
// searched, with no regex surprises.
package search

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Match is one matching line.
type Match struct {
	Line int    // 1-based line number
	Text string // the whole line, without the newline
}

// FileResult groups the matches of one file.
type FileResult struct {
	Path    string // relative to the search root, with forward slashes
	Matches []Match
}

// Result is the outcome of a search.
type Result struct {
	Files     []FileResult
	Total     int  // number of matches returned
	Truncated bool // true when the limit was reached and there may be more
}

// MaxFileSize is the largest file the folder walker reads.
const MaxFileSize = 2 << 20 // 2 MiB

// skipDirs are folders the walker never enters.
var skipDirs = map[string]bool{
	".git": true, "node_modules": true, "vendor": true, "dist": true, "build": true,
	".next": true, "target": true, "bin": true, "obj": true, ".venv": true, "__pycache__": true,
}

// Text searches root for query and returns at most limit matches.
func Text(ctx context.Context, root, query string, limit int) (Result, error) {
	if strings.TrimSpace(query) == "" {
		return Result{}, nil
	}
	if limit <= 0 {
		limit = 500
	}
	if isGitRepo(ctx, root) {
		res, err := gitGrep(ctx, root, query, limit)
		if err == nil || errors.Is(err, context.Canceled) {
			return res, err
		}
		// git failed for another reason: fall back to the walker.
	}
	return walk(ctx, root, query, limit)
}

func isGitRepo(ctx context.Context, root string) bool {
	cmd := exec.CommandContext(ctx, "git", "rev-parse", "--is-inside-work-tree")
	cmd.Dir = root
	out, err := cmd.Output()
	return err == nil && strings.TrimSpace(string(out)) == "true"
}

// gitGrep runs `git grep` with NUL separators so any path parses safely.
func gitGrep(ctx context.Context, root, query string, limit int) (Result, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	cmd := exec.CommandContext(ctx, "git", "-c", "core.quotepath=off",
		"grep", "-n", "-I", "-i", "-F", "-z", "--untracked", "--no-color", "-e", query)
	cmd.Dir = root
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return Result{}, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return Result{}, err
	}

	b := newBuilder()
	truncated := false
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for sc.Scan() {
		// path \0 line \0 text
		parts := strings.SplitN(sc.Text(), "\x00", 3)
		if len(parts) != 3 {
			continue
		}
		n, err := strconv.Atoi(parts[1])
		if err != nil {
			continue
		}
		if b.total == limit {
			truncated = true
			cancel() // stop git; we have enough
			break
		}
		b.add(filepath.ToSlash(parts[0]), Match{Line: n, Text: strings.TrimRight(parts[2], "\r")})
	}
	_, _ = io.Copy(io.Discard, stdout)
	waitErr := cmd.Wait()

	if truncated {
		return b.result(true), nil
	}
	if err := ctx.Err(); err != nil && !errors.Is(err, context.Canceled) {
		return Result{}, err
	}
	if waitErr != nil {
		var exitErr *exec.ExitError
		// Exit code 1 means "no matches", not an error.
		if errors.As(waitErr, &exitErr) && exitErr.ExitCode() == 1 && stderr.Len() == 0 {
			return b.result(false), nil
		}
		return Result{}, errors.New(strings.TrimSpace(stderr.String()))
	}
	return b.result(false), nil
}

// walk searches files under root without git.
func walk(ctx context.Context, root, query string, limit int) (Result, error) {
	needle := strings.ToLower(query)
	b := newBuilder()
	errLimit := errors.New("limit reached")

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if err != nil {
			return nil // unreadable entry: skip it
		}
		if d.IsDir() {
			if path != root && (skipDirs[d.Name()] || strings.HasPrefix(d.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() > MaxFileSize {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil || isBinary(data) {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		for i, line := range strings.Split(string(data), "\n") {
			if strings.Contains(strings.ToLower(line), needle) {
				if b.total == limit {
					return errLimit
				}
				b.add(rel, Match{Line: i + 1, Text: strings.TrimRight(line, "\r")})
			}
		}
		return nil
	})

	switch {
	case errors.Is(err, errLimit):
		return b.result(true), nil
	case err != nil:
		return Result{}, err
	}
	return b.result(false), nil
}

func isBinary(data []byte) bool {
	n := min(len(data), 8000)
	return bytes.IndexByte(data[:n], 0) >= 0
}

// builder collects matches grouped by file, in the order files are first seen.
type builder struct {
	index map[string]int
	files []FileResult
	total int
}

func newBuilder() *builder { return &builder{index: map[string]int{}} }

func (b *builder) add(path string, m Match) {
	i, ok := b.index[path]
	if !ok {
		i = len(b.files)
		b.index[path] = i
		b.files = append(b.files, FileResult{Path: path})
	}
	b.files[i].Matches = append(b.files[i].Matches, m)
	b.total++
}

func (b *builder) result(truncated bool) Result {
	// Stable, predictable order: by path; lines are already in file order.
	sort.SliceStable(b.files, func(i, j int) bool { return b.files[i].Path < b.files[j].Path })
	return Result{Files: b.files, Total: b.total, Truncated: truncated}
}

// MatchColumn returns the byte offset of the first case-insensitive
// occurrence of query in text, or -1.
func MatchColumn(text, query string) int {
	if query == "" {
		return -1
	}
	return strings.Index(strings.ToLower(text), strings.ToLower(query))
}
