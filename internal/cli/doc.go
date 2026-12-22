// Package cli owns Flashheart's command line: subcommands, flags (which may
// follow positional arguments), help and version output, board-root
// resolution (--root, $FLASHHEART_ROOT, else DefaultRoot, its one
// declaration) and exit codes.
//
// It chooses between a detached, foreground or background-child serve,
// asks for the server through Dependencies.RunApp with its own
// ServeOptions (never importing app, so the hook and mcp modes stay free
// of the web server; FH-169), presents the launch outcome, keeps the one
// registry of agents (each
// agent's hook adapter and, unless it has hooks only, its setup.Agent)
// that hook, setup and doctor read,
// passes an agent's protocol-text refresh (Claude Code's skill, Codex's
// section of AGENTS.md in $CODEX_HOME) to the session-start hook, runs
// the MCP server on stdio with the agent's project directory
// (CLAUDE_PROJECT_DIR, else the working directory) and its own binary path,
// waits for a question's answer (`await`, printing only the answer to
// stdout), and shows setup's plan, then applies it when the user says yes
// in a terminal (IsTerminal) or passes --yes, and merges one project into
// another (`merge`) after printing the store's preview, on the same terms.
// Usage errors exit 2 and
// failures exit 1, except `hook`,
// which always exits 0 and reports problems on stderr and in
// hook-errors.log (HOOK-1). The wait itself belongs to await,
// Singleserve composition to app,
// detaching to background, hook handling to hooks, the MCP tools to
// mcpserver, agent configuration to setup, planning and merging projects
// to store, live sessions to livesessions, and signals to cmd/flashheart.
package cli
