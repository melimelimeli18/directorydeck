package search

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func write(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
	require.NoError(t, os.WriteFile(p, []byte(content), 0o644))
}

func paths(r Result) []string {
	var out []string
	for _, f := range r.Files {
		out = append(out, f.Path)
	}
	return out
}

func TestWalkFolder(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a.txt", "hello\nnothing here\nHELLO again\n")
	write(t, root, "sub/b.go", "package b\n// say Hello\n")
	write(t, root, "node_modules/x.js", "hello from deps\n")
	write(t, root, ".hidden/c.txt", "hello hidden\n")
	write(t, root, "bin.dat", "hello\x00binary")

	r, err := Text(context.Background(), root, "hello", 100)
	require.NoError(t, err)

	assert.Equal(t, []string{"a.txt", "sub/b.go"}, paths(r))
	assert.Equal(t, 3, r.Total)
	assert.False(t, r.Truncated)
	assert.Equal(t, []Match{{1, "hello"}, {3, "HELLO again"}}, r.Files[0].Matches)
	assert.Equal(t, 2, r.Files[1].Matches[0].Line)
}

func TestWalkLimit(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a.txt", "x\nx\nx\nx\n")
	r, err := Text(context.Background(), root, "x", 2)
	require.NoError(t, err)
	assert.Equal(t, 2, r.Total)
	assert.True(t, r.Truncated)
}

func TestEmptyQuery(t *testing.T) {
	r, err := Text(context.Background(), t.TempDir(), "   ", 10)
	require.NoError(t, err)
	assert.Empty(t, r.Files)
}

func TestGitRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root := t.TempDir()
	run := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
	}
	run("init", "-q")
	write(t, root, ".gitignore", "ignored.txt\n")
	write(t, root, "tracked.txt", "find me\n")
	write(t, root, "dir with space/untracked.md", "also FIND me\n")
	write(t, root, "ignored.txt", "find me but ignored\n")
	run("add", "tracked.txt", ".gitignore")

	r, err := Text(context.Background(), root, "find me", 100)
	require.NoError(t, err)
	assert.Equal(t, []string{"dir with space/untracked.md", "tracked.txt"}, paths(r))
	assert.Equal(t, 1, r.Files[1].Matches[0].Line)

	t.Run("no matches is not an error", func(t *testing.T) {
		r, err := Text(context.Background(), root, "nothing-matches-this", 100)
		require.NoError(t, err)
		assert.Empty(t, r.Files)
	})

	t.Run("limit", func(t *testing.T) {
		r, err := Text(context.Background(), root, "me", 1)
		require.NoError(t, err)
		assert.Equal(t, 1, r.Total)
		assert.True(t, r.Truncated)
	})
}

func TestMatchColumn(t *testing.T) {
	assert.Equal(t, 4, MatchColumn("say Hello", "hello"))
	assert.Equal(t, -1, MatchColumn("nope", "hello"))
	assert.Equal(t, -1, MatchColumn("x", ""))
}
