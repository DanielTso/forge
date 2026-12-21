# MCP server

`forge mcp` serves forge's operations to AI clients over stdio. It reads newline-delimited JSON-RPC 2.0
until EOF, and answers `initialize` (protocol `2024-11-05`), `ping`, `tools/list` and `tools/call`. Five
tools exist: `list_types`, `doctor`, `new_project`, `add_components`, `upgrade`. Each tool returns its
report as JSON text in `result.content[0].text`.

## Sub-features

- `mcp-handshake`: `initialize` returns `serverInfo.name: "forge"` and the binary's version.
- `mcp-tools`: `tools/list` returns exactly the five tools with input schemas.
- `mcp-new`: `new_project` with `dry_run: true` lists files and conflicts. Without it, it writes the project, and unlike the CLI it does not run git init.
- `mcp-doctor`: `doctor` on a `dir` returns the same report as `forge doctor --json`.
- `mcp-add-upgrade`: `add_components` and `upgrade` act on `dir`, with `dry_run` honoured.
- `mcp-errors`: an unknown method returns error `-32601 Method not found: <name>`.

## How to get to it (user POV)

- An MCP client configured with the command `forge mcp`, for example Claude Code's `claude mcp add forge -- forge mcp`.
- By hand: pipe JSON-RPC lines into `forge mcp`.

## Driving it with forge-verify.sh

Preconditions:

- Baseline from [README.md](./README.md).
- `D=$($S native "$FORGE_VERIFY_RUN/work/mcp/mcpdemo")` gives an absolute native path. `mkdir -p "$FORGE_VERIFY_RUN/work/mcp"`.

- **Write the session.** Write one message per line to `"$FORGE_VERIFY_RUN/mcp-session.jsonl"`:
  ```
  {"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"verify","version":"0"}}}
  {"jsonrpc":"2.0","method":"notifications/initialized"}
  {"jsonrpc":"2.0","id":2,"method":"tools/list"}
  {"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"new_project","arguments":{"dir":"<D>","name":"mcpdemo","type":"python","dry_run":true}}}
  {"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"new_project","arguments":{"dir":"<D>","name":"mcpdemo","type":"python","author":"Verify Bot"}}}
  {"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"doctor","arguments":{"dir":"<D>"}}}
  {"jsonrpc":"2.0","id":6,"method":"nope"}
  ```
  with `<D>` replaced by `$D`.
- **Run.** Run `$S mcp mcp-session "$FORGE_VERIFY_RUN/mcp-session.jsonl"`. Exit `0`. There are 6 response lines; the notification gets none.
- **Handshake.** Response id 1 has `"protocolVersion":"2024-11-05"` and `"serverInfo":{"name":"forge","version":"verify (<sha>)"}`.
- **Tools.** Response id 2 lists the tool names `list_types`, `doctor`, `new_project`, `add_components`, `upgrade`.
- **Dry run then write.** In response id 3, the text has `"dry_run":true` and `"conflicts":[]`. In response id 4, it has `"dry_run":false` and the file list (`pyproject.toml`, `src/...`, `tests/...`). Run `$S snapshot mcp-new-files mcp/mcpdemo`. It shows those files and no `git repos:` line.
- **Doctor.** Response id 5's text has `"detected":{"type":"python","name":"mcpdemo"}`.
- **Error.** Response id 6 is `{"jsonrpc":"2.0","id":6,"error":{"code":-32601,"message":"Method not found: nope"}}`.

## Gotchas

- Tool results are JSON inside a JSON string. Parse `result.content[0].text` a second time before asserting on fields.
- Use absolute native paths for `dir`. On Windows that's `C:/...` from `$S native`. A git-bash path like `/c/tmp/...` does not error: `doctor` silently audits a directory with nothing in it and reports type `generic` with every component missing. That is a plausible-looking wrong answer.
- `new_project` over MCP never runs `git init`. The CLI does. Don't cite one as proof of the other.
- A tool failure comes back as a normal `result` with `"isError": true`, not as a JSON-RPC `error`. Check both.
- `forge mcp` exits at EOF. A session file with no trailing newline still has its last line processed.
