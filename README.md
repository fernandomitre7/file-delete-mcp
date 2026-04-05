# file-delete-mcp

MCP server that adds a `delete_file` tool to Claude Desktop — the one operation missing from the official Filesystem MCP. Files are moved to `~/.Trash/`, not permanently deleted.

## Tools

**`delete_file`** — move a file or directory to the macOS Trash.

| Field | Type | Required | Notes |
|-------|------|----------|-------|
| `path` | string | yes | Absolute path to the file or directory |
| `recursive` | boolean | no | Must be `true` when deleting a directory |

- Path must be within an allowed directory or the call is rejected.
- Collision in Trash: appends a timestamp suffix (`foo_20260404-153012.txt`).

**`list_allowed_directories`** — returns the allowed directories for this server instance. No inputs.

## Build

Requires Go 1.25+.

```sh
make build
# produces ./file-delete-mcp
```

## Claude Desktop setup

In `~/Library/Application Support/Claude/claude_desktop_config.json`:

```json
{
  "mcpServers": {
    "file-delete": {
      "command": "/Users/mitre/code/file-delete-mcp/file-delete-mcp",
      "args": [
        "/Users/mitre/code",
        "/path/to/other/allowed/dir"
      ]
    }
  }
}
```

`args` is the allowlist — Claude Desktop passes these to the binary at spawn time. Add or remove paths here, then restart Claude Desktop. No recompile needed.

## Manual testing

The server speaks JSON-RPC over stdio. Use a shell pipeline to test without Claude Desktop.

**1. Handshake only**

```sh
echo '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"test","version":"0.0.1"}}}' \
  | ./file-delete-mcp /tmp
```

**2. List tools** (initialize first, then tools/list)

```sh
(
  printf '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"test","version":"0.0.1"}}}\n'
  sleep 0.2
  printf '{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}\n'
  sleep 0.2
) | ./file-delete-mcp /tmp
```

**3. Delete a file**

```sh
touch /tmp/test-delete-me.txt

(
  printf '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"test","version":"0.0.1"}}}\n'
  sleep 0.2
  printf '{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"delete_file","arguments":{"path":"/tmp/test-delete-me.txt"}}}\n'
  sleep 0.2
) | ./file-delete-mcp /tmp

# confirm
ls ~/.Trash/test-delete-me.txt
```

**4. Path rejection** (path outside allowed dirs → isError: true)

```sh
(
  printf '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"test","version":"0.0.1"}}}\n'
  sleep 0.2
  printf '{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"delete_file","arguments":{"path":"/etc/hosts"}}}\n'
  sleep 0.2
) | ./file-delete-mcp /tmp
```

**5. Directory guard** (directory without `recursive: true` → isError: true)

```sh
mkdir -p /tmp/test-dir

(
  printf '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"test","version":"0.0.1"}}}\n'
  sleep 0.2
  printf '{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"delete_file","arguments":{"path":"/tmp/test-dir","recursive":false}}}\n'
  sleep 0.2
) | ./file-delete-mcp /tmp
```

**6. Trash collision** (same filename already in Trash → timestamp suffix)

```sh
touch /tmp/collision.txt
cp /tmp/collision.txt ~/.Trash/collision.txt  # pre-seed Trash

(
  printf '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"test","version":"0.0.1"}}}\n'
  sleep 0.2
  printf '{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"delete_file","arguments":{"path":"/tmp/collision.txt"}}}\n'
  sleep 0.2
) | ./file-delete-mcp /tmp

ls ~/.Trash/collision*
```
