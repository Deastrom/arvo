# arvo

CLI tool that bridges AI coding agents to Atlassian (Jira + Confluence) via the Atlassian MCP, without requiring the MCP to be loaded into agent context.

## Problem

The Atlassian MCP works well but consumes significant context window when loaded into an AI agent. AI agents already interact effectively with CLI tools (like `glab` for GitLab) via bash. `arvo` acts as a thin CLI that proxies to the Atlassian MCP — keeping the agent's context lean.

## Architecture

```
Agent (Claude Code / OpenCode)
  │ bash
  ▼
arvo (Go binary)
  │ MCP Streamable HTTP + OAuth 2.1
  ▼
mcp.atlassian.com/v2/mcp
```

## Installation

### From release

Download the binary for your platform from [Releases](https://github.com/Deastrom/arvo/releases) and place it on your `$PATH`.

### From source

```bash
go install github.com/Deastrom/arvo@latest
```

### With mise

```bash
mise use github:Deastrom/arvo
```

## Setup

```bash
arvo auth login     # OAuth 2.1 browser flow — picks your default Atlassian site
arvo auth status    # Verify credentials
```

## Usage

```bash
# Jira
arvo jira get EA-123                    # curated summary (default)
arvo jira get EA-123 --full             # full description + all comments
arvo jira get EA-123 --json             # curated JSON
arvo jira get EA-123 --raw              # raw MCP response
arvo jira search "project = EA AND status = 'In Progress' ORDER BY updated DESC"
arvo jira create --project EA --type Task --summary "Fix the thing" --description "..."
arvo jira comment EA-123 --body "Investigated — root cause is X"
arvo jira transitions EA-123            # list transition IDs for --to
arvo jira transition EA-123 --to <transition-id> [--resolution Done]

# Confluence
arvo confluence get <page-id>           # curated summary
arvo confluence get <page-id> --full    # full body + comments
arvo confluence get <page-id> --json    # curated JSON
arvo confluence search "space = ENG AND title ~ 'runbook'"

# Raw MCP escape hatch (see "How arvo wraps MCP")
arvo tools                              # list the server's top-level MCP tools
arvo call <tool-name> '{"key":"val"}'   # call any tool directly

# Global flags
arvo --cloud <cloud-id> jira get EA-123 # override default site
```

### Output modes

| Flag | Behaviour |
|------|-----------|
| _(none)_ | Curated human-readable summary — slim by default for agent use |
| `--full` | Expand full description and all comments |
| `--json` | Curated JSON of the parsed summary struct |
| `--raw` | Full raw MCP response (pass-through) |

`--full`, `--json`, and `--raw` are per-subcommand flags on `jira get`, `jira search`, `jira create`, `confluence get`, and `confluence search`.

> **Note:** The legacy global `--json` flag is deprecated. It now behaves as `--raw` with a warning. Use the subcommand-level `--json` or `--raw` instead.

## How arvo wraps MCP

arvo is a thin CLI over the [Atlassian Rovo MCP server](https://www.atlassian.com/platform/remote-mcp-server) v2 endpoint. It talks to the Atlassian MCP server only, never to the Jira or Confluence REST APIs. Each curated command is one or two MCP tool calls plus a formatter that turns the response into the slim summary, `--full` detail or `--json` struct. `--raw` prints the server's response verbatim and skips the formatter.

### Command → v2 tool

| Command | v2 tool | Key arguments | Extra call with `--full` |
|---|---|---|---|
| `auth login` (site lookup) | `getAccessibleAtlassianResources` | none | — |
| `jira get` | `getJiraIssue` | `view: "evidence"` | `listJiraIssueComments` |
| `jira search` | `searchJiraIssuesUsingJql` | `jql` | — |
| `jira create` | `createJiraIssue` | `projectKey`, `summary`, `issueType`, `description` | — |
| `jira transitions` | `executeRead` → `listJiraIssueTransitions` | `inputs.issueIdOrKey` | — |
| `jira transition` | `transitionJiraIssue` | `transitionId`, `fields.resolution` | — |
| `jira comment` | `addOrEditJiraIssueComment` | `commentBody` | — |
| `confluence get` | `getConfluenceContent` | `content_id`, `detail: "summary"` (`"full"` + `content_format: "markdown"` with `--full`) | `executeRead` → `listConfluenceComments` (`inputs["content-id"]`) |
| `confluence search` | `searchConfluence` | `cql` | — |

### Why these choices

- **`view: "evidence"` for issues.** v2's default `compact` view leaves out the issue type, reporter, links and parent. `evidence` returns those, which is closest to what v1 returned. `full` adds only project, watches and a status-change date.
- **Comments are fetched separately.** No v2 issue view and no Confluence detail level includes comment text, so `--full` makes a second call. The summary view shows only the comment count from `fields.comment.total` and no longer shows a "latest comment".
- **`detail: "summary"` for pages.** It is the cheap default: title, excerpt and version metadata. `--full` switches to `detail: "full"` with a markdown body.
- **Markdown, not ADF.** v2 returns issue descriptions, page bodies and comments as markdown, so arvo prints them verbatim. The ADF renderer was removed.
- **The `{"data": …}` envelope.** Every v2 response wraps its payload in `data`. The formatters unwrap it in one place (`internal/format/envelope.go`).
- **Fail loudly on shape changes.** A response without the `data` envelope or a required array (`data.issues`, `data.results`, `data.comments`, `data.transitions`) is an error. It goes to stderr with exit code 1 and nothing on stdout, so a future server-side change shows up on the first run, not as blank output.
- **Fields v2 doesn't return stay empty.** The curated `--json` keys are unchanged. v2 gives a page's `spaceId` but no space key or page URL, Confluence comments carry the author's account ID only, and search results carry no author.

### Using the raw MCP

`arvo tools` lists the server's top-level tools. Many more are reachable through `discover`, which searches the catalogue, plus `executeRead`, `executeWrite` and `executeDestructive`, which run a discovered tool by name:

```bash
arvo tools                                               # top-level tools and their input schemas
arvo call getJiraIssue '{"cloudId":"<id>","issueIdOrKey":"EA-123","view":"full"}'
arvo call discover '{"query":"jira issue transitions"}'  # find tools that are not top-level
arvo call executeRead '{"name":"listJiraIssueTransitions","cloudId":"<id>","inputs":{"issueIdOrKey":"EA-123"}}'
```

`discover` results name the `executeTool` to use and the tool's `inputs`. Pass those inputs under `inputs`, with `cloudId` at the top level. `arvo call` prints the raw response; pipe it to `jq` to read the `data` payload.

## Agent skill

Once installed, add this to your agent's skill config:

````markdown
# Skill: atlassian

Use `arvo` to interact with Jira and Confluence.

## Commands
- `arvo jira get EA-123` — curated issue summary
- `arvo jira get EA-123 --full` — full description and all comments
- `arvo jira get EA-123 --json` — curated JSON (good for parsing)
- `arvo jira search "project = EA AND assignee = currentUser()"` — search with JQL
- `arvo jira create --project EA --type Task --summary "..."` — create issue
- `arvo jira comment EA-123 --body "..."` — add comment
- `arvo jira transitions EA-123` — list transition IDs; `arvo jira transition EA-123 --to <id>` — apply one
- `arvo confluence get <page-id>` — curated page summary
- `arvo confluence get <page-id> --full` — full page body and comments
- `arvo confluence search "title ~ 'meeting'"` — search pages with CQL
- `arvo call <tool> '{}'` — call any MCP tool directly (escape hatch)
- `arvo call discover '{"query":"..."}'` — find tools beyond the top-level list, then run them with `arvo call executeRead '{"name":"...","cloudId":"...","inputs":{...}}'`

## Output flags (per subcommand)
- `--json` — curated JSON of the parsed summary
- `--full` — expand full description/body and all comments
- `--raw` — raw MCP response
````

## Development

```bash
mise install          # install Go + convco
mise run build        # build ./arvo
mise run test:unit    # unit tests
mise run test:contract # MCP protocol contract tests
mise run lint         # go vet
mise run release      # cross-compile all platforms → dist/
mise run changelog    # preview changelog
```

## Auth details

- OAuth 2.1 with PKCE (S256) via dynamic client registration against v2's authorization server, `https://auth.atlassian.com/VCeDsk8ZHncYF1g234fKtc4lNipbBhu3`, as named in `/v2/mcp`'s protected-resource metadata
- Requests every scope in v2's `scopes_supported` by default, as a standard MCP client does. Override with a `scopes` list in `~/.config/arvo/config.json`, e.g. `"scopes": ["offline_access", "read:jira:agent-interface"]`
- Tokens cached at `~/.config/arvo/tokens.json` (0600), along with the issuer that granted them. A saved `client_id` is reused only when its issuer matches v2. Tokens from any other issuer (e.g. the retired v1 endpoint) are rejected with a prompt to run `arvo auth login`
- Access token auto-refreshed on expiry
- Default site (`cloud_id`, `cloud_url`) stored at `~/.config/arvo/config.json`; v2 returns no site name, so login shows the URL

## License

MIT
