# Configuration

Pandora keeps its files in four directories: config, cache, state and data. `pandora paths` prints the exact paths on your machine:

```sh
pandora paths
```

## Default locations

Pandora uses the same XDG-style layout on every OS:

| Directory | Default | Override |
| --- | --- | --- |
| Config | `~/.config/pandora` | `XDG_CONFIG_HOME` or `PANDORA_HOME` |
| Cache | `~/.cache/pandora` | `XDG_CACHE_HOME` or `PANDORA_HOME` |
| State | `~/.local/state/pandora` | `XDG_STATE_HOME` or `PANDORA_HOME` |
| Data | `~/.local/share/pandora` | `XDG_DATA_HOME` or `PANDORA_HOME` |

On Windows the same directory names sit under your user profile (`%USERPROFILE%\.config\pandora`, `%USERPROFILE%\.cache\pandora` and `%USERPROFILE%\.local\state\pandora`), unless `HOME` or an XDG variable points elsewhere.

`PANDORA_HOME=/some/dir` puts all four under one directory: `/some/dir/config`, `/some/dir/cache`, `/some/dir/state` and `/some/dir/data`. This is how the tests and the development setup keep a separate configuration.

The home directory comes from `HOME`; when it is empty, Pandora asks the operating system for the user's home directory. Directories are created with mode `0700`; the config file is written with mode `0600`.

## Files

| Path | Contents |
| --- | --- |
| `config/config.toml` | Services, accounts, rules and installed clients. Never secrets. |
| `config/config.lock` | Lock used while writing the config. |
| `config/secrets.json` | Secrets, only when `PANDORA_SECRETS=file`. Mode `0600`. |
| `cache/tools/<service>.json` | Last tool catalog of each service, reused for 24 hours. |
| `data/skills/<name>/` | Your skill library. See [Skills](skills.md). |
| `cache/update.json` | Latest release found by the daily update check, and when you were last told about it. |
| `state/calls.jsonl` | Call log. Rotates to `calls.jsonl.1` at 10 MB. |
| `state/logs/daemon.log` | Output of the background daemon. |
| `state/logs/<service>__<account>.log` | stderr of a local MCP server. |
| `state/events/` | Webhook event queue. See [Webhooks](webhooks.md). |
| `state/locks/<service>__<account>.lock` | Lock used while refreshing an OAuth token. |
| `state/pandora.sock` | Daemon socket. If the path is too long for a Unix socket, it goes under the system temp directory, with a name made from the state directory so each Pandora home keeps its own daemon. |

## config.toml

The file has a version, the clients that have Pandora installed, and a table per service. Pandora writes it for you; edit it only when the CLI has no flag for what you need, and run `pandora sync` afterwards.

```toml
version = 1
integrations = ["claude-code", "codex", "opencode"]

[services.todoist]
kind = "mcp-http"
description = "Tasks and projects."
url = "https://ai.todoist.net/mcp"
auth = "oauth"
default_account = "personal"
expose = "compact"

[services.todoist.oauth]
client_id = "YOUR_CLIENT_ID"
scopes = ["data:read_write"]
redirect_port = 33418

[services.todoist.accounts.personal]
description = "Personal tasks"
readonly = true
allow = ["get-*", "find-*"]
deny = ["delete-*"]

[services.todoist.accounts.work]
description = "Work tasks"
# url = "https://work.example.com/mcp"   # optional endpoint override for one account

[services.github]
kind = "mcp-stdio"
description = "Issues and pull requests."
command = ["npx", "-y", "@modelcontextprotocol/server-github"]

[services.github.accounts.work]
secret_env = ["GITHUB_PERSONAL_ACCESS_TOKEN"]

[services.git]
kind = "command"
description = "Local git repositories."
default_account = "default"

[[services.git.tools]]
name = "log"
description = "Recent commits"
command = ["git", "-C", "{{repo}}", "log", "--max-count={{n}}", "--oneline"]
readonly = true
timeout_sec = 30

[services.git.tools.params.repo]
type = "string"
required = true
description = "Repository path"

[services.git.tools.params.n]
type = "integer"

[services.git.accounts.default]
```

### Service fields

| Key | Meaning |
| --- | --- |
| `kind` | `mcp-http`, `mcp-stdio`, `openapi`, `command` or `http`. |
| `description` | What the service is for. Shown in the skill and the UI. |
| `url` | Endpoint of an `mcp-http` service. |
| `urls` | Named base URLs of an `http` service. |
| `headers` | Templates for every request of an `http` service. A template can only use `{{env.NAME}}`. |
| `command` | Command that starts an `mcp-stdio` service. |
| `spec` | Path or URL of an `openapi` document. |
| `auth` | `oauth`, `header` or `none`. |
| `oauth.client_id` | Client ID of your own OAuth app. |
| `oauth.scopes` | Requested scopes. |
| `oauth.redirect_port` | Callback port when 33418 is busy. |
| `default_account` | Account used when a ref names only the service. |
| `expose` | `compact` or `direct` in MCP clients. Empty means `compact`. |
| `env` | Environment variables shared by the service. |
| `tools` | Tools of a `command` or `http` service. |

### Account fields

| Key | Meaning |
| --- | --- |
| `description` | What the account is for. |
| `url` | Optional endpoint override for this account. |
| `env` | Environment variables for this account. |
| `secret_env` | Names of secret environment variables. Values are in the secret store. |
| `secret_headers` | Names of secret HTTP headers. Values are in the secret store. |
| `readonly` | Block tools that are not marked read-only. |
| `allow` | Patterns of tools that may run. |
| `deny` | Patterns of tools that may never run. |
| `credentials_id` | Identifier Pandora uses to tell account generations apart. Leave it alone. |
| `webhook` | Webhook settings of this account. See below. |

### Command tool fields

| Key | Meaning |
| --- | --- |
| `name` | Tool name. Lowercase letters, digits and dashes, up to 32 characters. |
| `description` | What the tool does. |
| `command` | Command and arguments. `{{param}}` marks a parameter. |
| `http` | HTTP request of an `http` service. See below. |
| `params` | Map of parameter definitions. |
| `params.<name>.type` | `string`, `number`, `integer`, `boolean` or `array`. |
| `params.<name>.required` | Whether the argument is mandatory. |
| `params.<name>.description` | Description shown to the AI. |
| `readonly` | Marks the tool as read-only. |
| `timeout_sec` | Timeout in seconds. Empty means 60. |

An `http` tool describes a request instead of a command. It uses the same `params`, `readonly` and `timeout_sec`; the request is under `[services.X.tools.http]`:

| Key | Meaning |
| --- | --- |
| `http.url` | Name of the base URL. Empty uses the only URL. |
| `http.method` | `GET`, `HEAD`, `POST`, `PUT`, `PATCH` or `DELETE`. |
| `http.path` | Path after the base URL, starting with `/`. |
| `http.query` | Query parameters by name. Values are templates. |
| `http.headers` | Request headers by name. Values are templates. |
| `http.form` | Form fields by name. Cannot be used with `json`. |
| `http.json` | JSON fields by dotted path. Cannot be used with `form`. |

```toml
[services.shop]
kind = "http"
description = "Orders."
default_account = "store"
auth = "none"

[services.shop.urls]
api = "https://api.example.com"
admin = "https://admin.example.com"

[services.shop.headers]
Authorization = "Bearer {{env.API_TOKEN}}"

[services.shop.accounts.store]
env = { STORE_ID = "42" }
secret_env = ["API_TOKEN"]

[[services.shop.tools]]
name = "orders"
description = "List orders"
readonly = true

[services.shop.tools.http]
url = "api"
method = "GET"
path = "/v1/stores/{{env.STORE_ID}}/orders"
query = { limit = "{{limit}}" }

[services.shop.tools.params.limit]
type = "integer"
```

### Webhooks and event readers

A webhook belongs to an account. The receiver settings are global:

```toml
[webhooks]
port = 43123
tunnel = "tailscale"
public_url = "https://machine.tailnet.ts.net/pandora"

[[readers]]
name = "worker"
service = "instagram"
account = "store"
topic = "comments"
command = ["/Users/me/scripts/reply.sh"]
timeout_sec = 60

[services.instagram.accounts.store.webhook]
id = "0123456789abcdef0123456789abcdef"
style = "hmac"
challenge = "hub"
topic_fields = ["entry.0.changes.0.field", "entry.0.messaging"]
```

| `[webhooks]` key | Meaning |
| --- | --- |
| `port` | Fixed local port of the receiver. Pandora chooses one when the first webhook is added. |
| `tunnel` | `tailscale` or `url`. Empty means no tunnel. |
| `public_url` | Public base used in the Callback URLs. |

| `[[readers]]` key | Meaning |
| --- | --- |
| `name` | Reader name. `ai` and `default` are reserved. |
| `service`, `account`, `topic` | Optional filter. Empty means any. |
| `command` | Program and arguments. The program receives the event as JSON on stdin. |
| `timeout_sec` | Timeout in seconds. Empty means 60. |

| Webhook key | Meaning |
| --- | --- |
| `id` | Random id in the callback path. |
| `style` | `hmac`, `token` or `none`. |
| `challenge` | `hub` when the service uses the hub challenge. |
| `signature_header`, `signature_prefix`, `encoding` | HMAC details. Empty uses `X-Hub-Signature-256`, `sha256=` and `hex`. |
| `token_header`, `token_query` | Where a `token` style delivery carries its token. |
| `topic_header`, `topic_fields` | Where the topic comes from: a header or a dotted JSON path. |
| `id_header` | Header with the delivery id, used for deduplication. |

The signing secret and the verify token live in the secret store, never in this file.

### Skills

Pandora records where each installed skill came from:

```toml
[skills.pdf]
kind = "git"
location = "https://github.com/anthropics/skills.git"
path = "skills/pdf"
commit = "e4bb5d9c..."
hash = "sha256:..."
installed_at = 2026-11-28T05:00:00Z
```

| Key | Meaning |
| --- | --- |
| `kind` | `git`, `url`, `local` or `import`. |
| `location` | Git address, download link or folder. |
| `ref` | Tag, branch or commit, when you chose one. |
| `path` | Folder of the skill inside the source. |
| `commit` | Commit installed, for git sources. |
| `hash` | Hash of the files installed, used to spot your own edits. |

Skills you create with `pandora skill new` have no entry. The skills themselves live in the data directory, not in this file.

## Secrets

`config.toml` holds no secret value. It holds the names in `secret_env` and `secret_headers`; the values live in the secret store. The same applies to OAuth tokens and client secrets. Never copy a value into the config file, and never paste a config file into an issue without checking it.

## Environment variables

| Variable | Effect |
| --- | --- |
| `PANDORA_HOME` | Put config, cache and state under `<dir>/config`, `<dir>/cache` and `<dir>/state`. |
| `PANDORA_SECRETS=file` | Store secrets in `config/secrets.json` instead of the OS keychain. Default: the OS keychain. |
| `PANDORA_NO_BROWSER=1` | Do not open a browser for `pandora ui` or an OAuth login. The URL is still printed. |
| `PANDORA_NO_DAEMON=1` | Bypass the background daemon and connect directly. |
| `PANDORA_CLIENT` | Override the client name recorded in the call log. |
| `PANDORA_NO_UPDATE_CHECK=1` | Do not check GitHub for a newer release and do not show the update notice. |
| `HOME` | Home directory used for the default paths. |
| `XDG_CONFIG_HOME`, `XDG_CACHE_HOME`, `XDG_STATE_HOME`, `XDG_DATA_HOME` | Override the four base directories. |

`PANDORA_VERSION` and `PANDORA_INSTALL_DIR` are read by the install script, not by the `pandora` command. See [Getting started](getting-started.md).

See [Safety](safety.md) for the rules and the call log, and [AI clients](ai-clients.md) for the files Pandora writes into each client.
