# MCP Server Guide

ZeroRoute ships a built-in Model Context Protocol (MCP) server
(`internal/mcpserver`) exposing gateway operations over JSON-RPC 2.0. Two
transports are supported:

- **stdio** — newline-delimited JSON-RPC, for locally managed IDE processes
  (Claude Code, Cursor, other MCP clients).
- **HTTP** — `POST /api/mcp` on the gateway's HTTP listener (default
  `http://localhost:20128/api/mcp`).

## Authentication

The server requires a non-empty `ZEROROUTE_MCP_TOKEN` environment variable. An
empty or unset token disables the server entirely:

- **stdio** — terminates with a diagnostic message at startup.
- **HTTP** — every request answers `403 Forbidden`.

HTTP callers authenticate with either header:

```
Authorization: Bearer <token>
X-MCP-Token: <token>
```

The token must match the environment value exactly (constant-time compare).
Pre-rename spellings (`ROUTERX_MCP_TOKEN`) are accepted via `internal/envcompat`
with a deprecation warning.

### Supplying the token

**systemd** — add to the service unit, then `systemctl --user daemon-reload && zeroroute service restart`:

```ini
Environment=ZEROROUTE_MCP_TOKEN=<your-token>
```

**Docker** — pass `-e ZEROROUTE_MCP_TOKEN=<your-token>` to `docker run`, or set
it under the `environment:` section of `docker-compose.yml`.

**Desktop/tray** — provide the variable through the launcher environment.

Keep tokens out of committed files. Rotating a token requires restarting the
gateway and updating every client.

## Client configuration

For Claude Code, Cursor, or any MCP client using the `mcpServers` shape:

```json
{
  "mcpServers": {
    "zeroroute": {
      "url": "http://localhost:20128/api/mcp",
      "headers": {
        "Authorization": "Bearer <your-token>"
      }
    }
  }
}
```

## JSON-RPC protocol

Supported methods: `initialize`, `tools/list`, `tools/call`. Any other method
answers a JSON-RPC method-not-found error.

Tool discovery:

```json
{"jsonrpc":"2.0","id":11,"method":"tools/list"}
```

Health check:

```json
{"jsonrpc":"2.0","id":12,"method":"tools/call","params":{"name":"get_health","arguments":{}}}
```

## Available tools (14)

| Tool | Purpose |
|---|---|
| `list_keys` | API-key metadata (no raw secrets). |
| `get_health` | Gateway health and version. |
| `list_models` | Model catalog per provider (see `GET /v1/models` for the live catalog). |
| `list_combos` | Combo configurations with strategies. |
| `cache_stats` | Semantic cache statistics (see `GET /api/cache`). |
| `usage_summary` | Usage aggregated by provider (prompt/completion/cost). |
| `security_log` | Recent security events; optional `limit` (default 50). |
| `notifications` | Notification feed with unread count. |
| `resilience_status` | Circuit-breaker states per provider (see `GET /api/resilience/status`). |
| `team_usage` | Usage report for one team; requires `team_id`. |
| `backup_create` | Trigger an immediate database backup (see `POST /api/settings/auto-backup`). |
| `quota_check` | Per-connection quota snapshot (see `GET /api/usage/{connectionId}`). |
| `list_providers` | Provider connections with status. |
| `get_settings` | Current gateway settings. |

Business-level failures surface as tool-level errors in the JSON-RPC response,
not protocol errors. Several tools return pointers to fuller dashboard APIs
rather than duplicating them inline; the dashboard surface remains the
authoritative view.
