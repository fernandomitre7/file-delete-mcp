package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// realDir resolves symlinks on the temp dir path, matching how main() normalizes allowed dirs.
// On macOS, t.TempDir() returns /var/folders/... but EvalSymlinks resolves to /private/var/folders/...
func realDir(t *testing.T) string {
	t.Helper()
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// --- isAllowed ---

func TestIsAllowed(t *testing.T) {
	dir := realDir(t)
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "file.txt")
	if err := os.WriteFile(file, nil, 0644); err != nil {
		t.Fatal(err)
	}

	other := t.TempDir()

	cases := []struct {
		name    string
		path    string
		dirs    []string
		allowed bool
	}{
		{"file in allowed dir", file, []string{dir}, true},
		{"subdir in allowed dir", sub, []string{dir}, true},
		{"exact dir match", dir, []string{dir}, true},
		{"path in other dir", file, []string{other}, false},
		{"nonexistent path", filepath.Join(dir, "nope.txt"), []string{dir}, false},
		{"empty dirs", file, []string{}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, ok := isAllowed(tc.path, tc.dirs)
			if ok != tc.allowed {
				t.Errorf("isAllowed(%q) = %v, want %v", tc.path, ok, tc.allowed)
			}
		})
	}
}

// --- trashPath ---

func TestTrashPath(t *testing.T) {
	trashDir := t.TempDir()

	t.Run("no collision", func(t *testing.T) {
		got := trashPath("foo.txt", trashDir)
		want := filepath.Join(trashDir, "foo.txt")
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})

	t.Run("collision with extension", func(t *testing.T) {
		// Create the collision file.
		if err := os.WriteFile(filepath.Join(trashDir, "bar.txt"), nil, 0644); err != nil {
			t.Fatal(err)
		}
		got := trashPath("bar.txt", trashDir)
		if got == filepath.Join(trashDir, "bar.txt") {
			t.Error("expected timestamped name, got original")
		}
		base := filepath.Base(got)
		if !strings.HasPrefix(base, "bar_") || !strings.HasSuffix(base, ".txt") {
			t.Errorf("unexpected collision name: %q", base)
		}
	})

	t.Run("collision without extension", func(t *testing.T) {
		if err := os.WriteFile(filepath.Join(trashDir, "baz"), nil, 0644); err != nil {
			t.Fatal(err)
		}
		got := trashPath("baz", trashDir)
		if got == filepath.Join(trashDir, "baz") {
			t.Error("expected timestamped name, got original")
		}
		base := filepath.Base(got)
		if !strings.HasPrefix(base, "baz_") {
			t.Errorf("unexpected collision name: %q", base)
		}
	})
}

// --- integration helpers ---

func newTestSession(t *testing.T, dirs []string, trashDir string) (*mcp.ClientSession, func()) {
	t.Helper()
	srv := buildServer(dirs, trashDir)
	t1, t2 := mcp.NewInMemoryTransports()

	ctx := context.Background()
	ss, err := srv.Connect(ctx, t1, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}

	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	cs, err := client.Connect(ctx, t2, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}

	return cs, func() {
		cs.Close()
		ss.Close()
	}
}

func callTool(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) *mcp.CallToolResult {
	t.Helper()
	result, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      name,
		Arguments: args,
	})
	if err != nil {
		t.Fatalf("CallTool(%q): %v", name, err)
	}
	return result
}

func resultText(result *mcp.CallToolResult) string {
	if len(result.Content) == 0 {
		return ""
	}
	if tc, ok := result.Content[0].(*mcp.TextContent); ok {
		return tc.Text
	}
	return ""
}

// --- delete_file integration ---

func TestDeleteFile(t *testing.T) {
	allowedDir := realDir(t)
	trashDir := realDir(t)
	cs, cleanup := newTestSession(t, []string{allowedDir}, trashDir)
	defer cleanup()

	t.Run("delete file success", func(t *testing.T) {
		f := filepath.Join(allowedDir, "delete_me.txt")
		if err := os.WriteFile(f, []byte("hello"), 0644); err != nil {
			t.Fatal(err)
		}

		result := callTool(t, cs, "delete_file", map[string]any{"path": f, "recursive": false})
		if result.IsError {
			t.Fatalf("unexpected error: %s", resultText(result))
		}
		if _, err := os.Stat(f); !os.IsNotExist(err) {
			t.Error("file still exists at source")
		}
		entries, _ := os.ReadDir(trashDir)
		if len(entries) == 0 {
			t.Error("trash dir is empty, expected file")
		}
	})

	t.Run("delete dir without recursive", func(t *testing.T) {
		d := filepath.Join(allowedDir, "mydir")
		if err := os.Mkdir(d, 0755); err != nil {
			t.Fatal(err)
		}

		result := callTool(t, cs, "delete_file", map[string]any{"path": d, "recursive": false})
		if !result.IsError {
			t.Error("expected isError=true for dir without recursive")
		}
		if _, err := os.Stat(d); err != nil {
			t.Error("dir should still exist")
		}
	})

	t.Run("delete dir with recursive", func(t *testing.T) {
		d := filepath.Join(allowedDir, "rmdir")
		if err := os.Mkdir(d, 0755); err != nil {
			t.Fatal(err)
		}

		result := callTool(t, cs, "delete_file", map[string]any{"path": d, "recursive": true})
		if result.IsError {
			t.Fatalf("unexpected error: %s", resultText(result))
		}
		if _, err := os.Stat(d); !os.IsNotExist(err) {
			t.Error("dir still exists at source")
		}
	})

	t.Run("path outside allowed dirs", func(t *testing.T) {
		outside := t.TempDir()
		f := filepath.Join(outside, "secret.txt")
		os.WriteFile(f, nil, 0644)

		result := callTool(t, cs, "delete_file", map[string]any{"path": f, "recursive": false})
		if !result.IsError {
			t.Error("expected isError=true for path outside allowed dirs")
		}
	})

	t.Run("nonexistent path", func(t *testing.T) {
		f := filepath.Join(allowedDir, "ghost.txt")

		result := callTool(t, cs, "delete_file", map[string]any{"path": f, "recursive": false})
		if !result.IsError {
			t.Error("expected isError=true for nonexistent path")
		}
	})

	t.Run("symlink escaping allowed dir", func(t *testing.T) {
		outside := realDir(t)
		target := filepath.Join(outside, "secret.txt")
		if err := os.WriteFile(target, []byte("secret"), 0644); err != nil {
			t.Fatal(err)
		}

		link := filepath.Join(allowedDir, "escape")
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}

		result := callTool(t, cs, "delete_file", map[string]any{"path": link, "recursive": false})
		if !result.IsError {
			t.Error("expected isError=true: symlink resolves outside allowed dir")
		}
		if _, err := os.Stat(target); err != nil {
			t.Error("target file should be untouched")
		}
	})
}

// --- list_allowed_directories integration ---

func TestListAllowedDirectories(t *testing.T) {
	dir1 := realDir(t)
	dir2 := realDir(t)
	trashDir := realDir(t)

	cs, cleanup := newTestSession(t, []string{dir1, dir2}, trashDir)
	defer cleanup()

	result := callTool(t, cs, "list_allowed_directories", map[string]any{})
	if result.IsError {
		t.Fatalf("unexpected error: %s", resultText(result))
	}
	text := resultText(result)
	for _, dir := range []string{dir1, dir2} {
		if !strings.Contains(text, dir) {
			t.Errorf("response missing dir %q: %s", dir, text)
		}
	}
}
