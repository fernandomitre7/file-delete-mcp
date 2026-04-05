package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var allowedDirs []string

func isAllowed(path string) bool {
	abs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	for _, dir := range allowedDirs {
		if abs == dir || strings.HasPrefix(abs, dir+string(os.PathSeparator)) {
			return true
		}
	}
	return false
}

func trashPath(name string) string {
	home, _ := os.UserHomeDir()
	trash := filepath.Join(home, ".Trash")
	dest := filepath.Join(trash, name)
	if _, err := os.Lstat(dest); os.IsNotExist(err) {
		return dest
	}
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	stamp := time.Now().Format("20060102-150405")
	return filepath.Join(trash, fmt.Sprintf("%s_%s%s", base, stamp, ext))
}

type DeleteInput struct {
	Path      string `json:"path"      jsonschema:"Absolute path to the file or directory to delete"`
	Recursive bool   `json:"recursive" jsonschema:"Must be true when deleting a directory. Ignored for files."`
}

type ListDirsInput struct{}

func main() {
	allowedDirs = os.Args[1:]
	if len(allowedDirs) == 0 {
		log.Fatal("usage: file-delete-mcp <allowed-dir> [<allowed-dir>...]")
	}

	// Resolve to absolute paths.
	for i, d := range allowedDirs {
		abs, err := filepath.Abs(d)
		if err != nil {
			log.Fatalf("bad path %q: %v", d, err)
		}
		allowedDirs[i] = abs
	}

	server := mcp.NewServer(&mcp.Implementation{
		Name:    "file-delete",
		Version: "v1.0.0",
	}, nil)

	mcp.AddTool(server, &mcp.Tool{
		Name: "delete_file",
		Description: fmt.Sprintf(
			"Move a file or directory to the macOS Trash. Use when the user explicitly asks to delete, remove, or trash a file or folder. For directories, you must pass recursive: true. Allowed directories:\n%s",
			strings.Join(allowedDirs, "\n"),
		),
	}, func(_ context.Context, _ *mcp.CallToolRequest, input DeleteInput) (*mcp.CallToolResult, any, error) {
		if !isAllowed(input.Path) {
			return &mcp.CallToolResult{
				IsError: true,
				Content: []mcp.Content{&mcp.TextContent{Text: fmt.Sprintf("path not in allowed directories: %s", input.Path)}},
			}, nil, nil
		}

		info, err := os.Lstat(input.Path)
		if err != nil {
			return &mcp.CallToolResult{
				IsError: true,
				Content: []mcp.Content{&mcp.TextContent{Text: fmt.Sprintf("stat failed: %v", err)}},
			}, nil, nil
		}

		if info.IsDir() && !input.Recursive {
			return &mcp.CallToolResult{
				IsError: true,
				Content: []mcp.Content{&mcp.TextContent{Text: "path is a directory; set recursive: true to delete it"}},
			}, nil, nil
		}

		dest := trashPath(filepath.Base(input.Path))
		if err := os.Rename(input.Path, dest); err != nil {
			return &mcp.CallToolResult{
				IsError: true,
				Content: []mcp.Content{&mcp.TextContent{Text: fmt.Sprintf("rename failed: %v", err)}},
			}, nil, nil
		}

		return &mcp.CallToolResult{
			Content: []mcp.Content{&mcp.TextContent{Text: fmt.Sprintf("moved to Trash: %s", dest)}},
		}, nil, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_allowed_directories",
		Description: "List the directories this server is allowed to delete files from.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, _ ListDirsInput) (*mcp.CallToolResult, any, error) {
		return &mcp.CallToolResult{
			Content: []mcp.Content{&mcp.TextContent{Text: strings.Join(allowedDirs, "\n")}},
		}, nil, nil
	})

	if err := server.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
