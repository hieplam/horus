# 0056. A script calls a horus tool through a command that is an MCP client

- **Status:** Accepted
- **Date:** 2026-12-09
- **Deciders:** the owner, who asked for commands of the horus program for a script

## Context

- An agent makes an image or speech with the MCP tools of the horus server. A
  script has no MCP client: it starts a program and reads its output.
- On 2026-12-09 the owner decided that each tool of another repo is a script
  that runs without an agent. One script calls `generate_speech` about 100
  times, one call after the other. The owner wanted a command of the horus
  program, not an MCP client in each script.
- horus had no command for speech. `horus run-illustration` makes an image,
  but it calls ComfyUI directly: it does not use the job queue of the stack,
  and it has flags that `generate_image` does not have.
- A command with its own copy of the steps of a tool gives another result
  than the tool after the next change of the tool.
- The stack already has two ways in for an MCP client: `docker exec -i
  <stack>-api horus mcp` and `/mcp` over HTTP
  ([ADR 0030](0030-horus-api-serves-mcp-over-stdio-and-http.md)).

## Decision

- horus has one command for each of the 4 tools that a script needs. The name
  of the command is the name of the tool with `-` for `_`:
  `horus list-workflows`, `horus describe-workflow`, `horus generate-image`
  and `horus generate-speech`.
- Each command is an MCP client. It calls the tool of a horus MCP server, and
  it holds no step of the tool.
- The standard output is one JSON document on one line: the JSON text of the
  tool result, the envelope `{"ok", "result", "error"}`. The command adds no
  field and removes none.
- Progress and the log of the server go to the standard error.
- The exit code is 0 when `ok` is `true`, 1 when `ok` is `false`, and 2 for
  a flag that does not parse. With exit code 2 the standard output is empty.
- A command has a flag for each argument of its tool, and no other argument.
  The text argument (`text`, `subject`) also has a flag that names a UTF-8
  file, because a Windows command line can lose characters.
- A route flag names the server: no flag is the tools in the process of the
  command, `-docker` is `horus mcp` in the container `<stack>-api`, and
  `-http` is `/mcp` of horus api with the token of `HORUS_API_TOKEN`.
- When the server of the route does not answer, the command prints an
  envelope with `ok` `false` and the code `NOT_READY`.
- A command asks nothing on the terminal.
- `install_workflow` and `uninstall_workflow` get no such command: they need
  the consent of a person, and `horus setup` and `horus uninstall` do that
  work for a person.

## Consequences

- A change of a tool (a new argument is the exception) needs no change of a
  command: a new field of a result is in the output of the command at once.
- A new argument of one of the 4 tools needs a new flag of its command.
- The result of a command in the stack is the result of the stack:
  `result.path` is the host path of a shared folder, and `download_url` is
  the download route.
- Without a route flag and without the stack, each run of
  `horus generate-speech` starts a speech worker and loads the models (5 to
  20 s). A script with many calls uses the stack.
- `horus run-illustration` stays. It is a tool for work on a workflow, with
  ComfyUI directly. It is not the command of a script.
- To reverse this decision, delete the 4 commands and
  `cmd/horus/toolcall.go`. No tool changes.
