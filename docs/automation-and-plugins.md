# Local Control API, CLI, Webhooks & Sidecar Plugins

This guide documents Maidoro's local automation interfaces (introduced in v0.9.0):

1. [Local HTTP + SSE Control API](#local-http--sse-control-api)
2. [`maidoro-cli` Command-Line Interface](#maidoro-cli)
3. [Outbound Webhooks](#outbound-webhooks)
4. [Sidecar Plugin Protocol](#sidecar-plugin-protocol)

All automation features are **disabled by default** and can be configured under **Settings → Hotkeys & Advanced**.

---

## Local HTTP + SSE Control API

- **Bind address**: `127.0.0.1:<port>` (default port `38421`, loopback only).
- **DNS Rebinding protection**: Only `Host: 127.0.0.1:<port>` and `Host: localhost:<port>` are accepted.
- **Authentication**: Except `/v1/health`, all endpoints require `Authorization: Bearer <token>`.
  - The user API token is stored at `%APPDATA%\Maidoro\api_token` (excluded from JSON backups) and can be viewed or rotated in Settings.
  - Running plugins receive per-instance ephemeral tokens scoped to their declared `permissions` and `events`.

### Endpoints

| Method & Path | Required Permission (Plugins) | Description |
| --- | --- | --- |
| `GET /v1/health` | *(none)* | Health check; returns `{"ok": true, "version": "..."}` |
| `GET /v1/status` | `timer:read` | Current timer snapshot and active task |
| `POST /v1/timer/start` | `timer:control` | Start or resume timer |
| `POST /v1/timer/pause` | `timer:control` | Pause timer |
| `POST /v1/timer/toggle` | `timer:control` | Toggle start/pause |
| `POST /v1/timer/skip` | `timer:control` | Skip current phase |
| `POST /v1/timer/reset` | `timer:control` | Reset current phase |
| `GET /v1/tasks` | `tasks:read` | List today's task queue |
| `POST /v1/tasks` | `tasks:write` | Create a task (`{"title", "estimatedPomodoros", "tag"}`) |
| `PATCH /v1/tasks/{id}` | `tasks:write` | Update task fields |
| `POST /v1/tasks/{id}/done` | `tasks:write` | Toggle task completion |
| `POST /v1/tasks/{id}/select` | `tasks:write` | Set active task |
| `GET /v1/stats/today` | `records:read` | Today's focus summary |
| `GET /v1/stats/weekly?offset=0` | `records:read` | Weekly report (`0` = this week, `-1` = last week) |
| `GET /v1/media` | `media:control` | Current Windows SMTC media session state |
| `POST /v1/media/play` | `media:control` | Resume active media session |
| `POST /v1/media/pause` | `media:control` | Pause active media session |
| `POST /v1/notify` | `notify` | Show desktop notification (`{"title", "body"}`, rate-limited) |
| `GET /v1/events` | *(authenticated)* | Server-Sent Events (SSE) stream of lifecycle events |
| `GET /v1/plugin/kv` | `kv` *(plugin only)* | List keys in plugin-private KV store |
| `GET/PUT/DELETE /v1/plugin/kv/{key}` | `kv` *(plugin only)* | Read, write, or delete a plugin-private KV entry |
| `GET /v1/plugin/settings` | *(plugin only)* | Read merged plugin settings (schema defaults + saved values) |

### Supported Events

Used by SSE (`/v1/events`), Webhooks, and `plugin.json` `events`:

- `focus.started`
- `focus.completed`
- `break.started`
- `break.ended`
- `timer.paused`
- `timer.resumed`
- `round.skipped`
- `task.completed`
- `settings.changed`
- `lock.changed`

Plugins also receive `plugin.settings.changed` on `/v1/events` whenever the user updates their plugin settings in the UI.

---

## `maidoro-cli`

`maidoro-cli.exe` is a standalone console binary that talks to the Local Control API using `%APPDATA%\Maidoro\settings.json` and `%APPDATA%\Maidoro\api_token`.

```powershell
maidoro-cli status [--json]
maidoro-cli start|pause|toggle|skip|reset
maidoro-cli task list [--json]
maidoro-cli task add "Write docs" --est 2 --tag Docs
maidoro-cli task done <task-id>
```

---

## Outbound Webhooks

Configured under **Settings → Hotkeys & Advanced → Outbound Webhooks**.

- **Delivery**: `POST` with `Content-Type: application/json; charset=utf-8` and `User-Agent: Maidoro/<version>`.
- **Retries**: Retries network errors, `429`, and `5xx` responses with backoff (`2s`, `8s`, `30s`).
- **Headers**:
  - `X-Maidoro-Event`: event type (e.g. `focus.completed`)
  - `X-Maidoro-Delivery`: unique event ID
  - `X-Maidoro-Timestamp`: Unix timestamp in seconds
  - `X-Maidoro-Signature`: present when a secret is configured; format `sha256=<hex>`
- **Signature Verification**: Compute `HMAC-SHA256(secret, "<timestamp>.<raw-body>")` and compare in constant time against the hex digest after `sha256=`.
- **Backup Hygiene**: Webhook secrets are automatically cleared on JSON backup export.

---

## Sidecar Plugin Protocol

Sidecar plugins are standalone executables discovered from:

1. `<maidoro.exe directory>\plugins\<plugin-id>\`
2. `%APPDATA%\Maidoro\plugins\<plugin-id>\`

New plugins are **disabled by default** and must be explicitly enabled by the user.

> **Trust boundary**: Plugins run as child processes under the current OS user account (cleaned up via Windows Job Objects on exit). `permissions` restrict Maidoro API access only—they are **not** an OS-level sandbox.

### Manifest (`plugin.json`)

See [`plugins/example-hello/`](../plugins/example-hello/) for a complete working example.

```json
{
  "schemaVersion": 1,
  "id": "example-hello",
  "name": "Example Hello",
  "version": "0.2.0",
  "description": "Official sample sidecar using the unified HTTP + SSE API.",
  "command": "example-hello.exe",
  "args": [],
  "events": ["focus.started", "focus.completed"],
  "permissions": ["timer:read", "notify", "kv"],
  "settingsSchema": [
    {
      "key": "greeting",
      "label": "Focus Greeting",
      "type": "string",
      "description": "Notification body sent when focus starts.",
      "default": "Focus started!"
    },
    {
      "key": "notifyOnFocus",
      "label": "Notify on Focus Start",
      "type": "boolean",
      "default": true
    }
  ]
}
```

- `id`: lowercase alphanumeric + hyphens, 2–48 chars (`^[a-z0-9][a-z0-9-]{1,47}$`).
- `command`: relative path inside the plugin directory or bare executable name (must not be absolute or contain `..`).
- `settingsSchema[].type`: `"string"`, `"secret"`, `"boolean"`, or `"number"`. Rendered automatically in Settings; values are stored in `%APPDATA%\Maidoro\plugin_data\` (excluded from JSON backups).

### Runtime Environment & Lifecycle

Maidoro launches each enabled plugin with `cmd.Dir` set to the plugin directory and injects:

- `MAIDORO_PLUGIN_ID`
- `MAIDORO_PLUGIN_DIR`
- `MAIDORO_LOCALE`
- `MAIDORO_APP_VERSION`
- `MAIDORO_API_URL` (e.g. `http://127.0.0.1:<port>`)
- `MAIDORO_API_TOKEN` (ephemeral `mp_...` bearer token scoped to the manifest)

**Graceful shutdown**: When stopping a plugin, Maidoro closes its `stdin` pipe before terminating the process. Plugins should watch `stdin` for EOF and exit cleanly.
