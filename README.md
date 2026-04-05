# file-delete-mcp

MCP server that adds `delete_file` to Claude Desktop — the operation missing from the official Filesystem MCP. Files go to `~/.Trash/`, not permanently deleted.

## Setup

```bash
git clone https://github.com/fernandomitre7/file-delete-mcp
cd file-delete-mcp
make build
# produces ./file-delete-mcp (requires Go 1.25+)
make test    # unit + MCP integration tests
```

## Usage

Register in `~/Library/Application Support/Claude/claude_desktop_config.json`:

```json
{
  "mcpServers": {
    "file-delete": {
      "command": "/path/to/file-delete-mcp",
      "args": [
        "/Users/{user}/code",
        "/path/to/other/allowed/dir"
      ]
    }
  }
}
```

Restart Claude Desktop. Claude can now delete files and directories within the allowed paths.

## Notes

- Two tools: `delete_file` (requires `recursive: true` for directories) and `list_allowed_directories`
- Allowed dirs are CLI args at spawn time — edit `claude_desktop_config.json` and restart to change them; no recompile needed
- Trash via `os.Rename` — atomic, recoverable, no CGo, no shell-out
- Collision in Trash: appends timestamp suffix (`foo_20260404-153012.txt`, matches Finder behavior)
- Manual testing: pipe raw JSON-RPC over stdin — `./file-delete-mcp /tmp` accepts stdio; use `initialize` → `tools/list` → `tools/call` sequence
