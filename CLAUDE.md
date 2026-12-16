@AGENTS.md

## Gotchas & Anti-Patterns

The default stack (re-rack, re-rack-db, port 2463, pgdata) is a disposable test instance on dev machines. Its fixed container_name entries collide across projects, and plain `docker compose down` here targets it, so run throwaway tests under their own `-p` project.

## Subagents

- Use `.claude/agents/frontend-dev.md` for Svelte and shared TypeScript changes.
- Use `.claude/agents/backend-dev.md` for handlers, permissions and migrations.
- Use `.claude/agents/tester.md` for regression tests, mutation checks and isolated E2E.
- Use `.claude/agents/security-reviewer.md` to review trust boundaries and access control.
- Use `.claude/agents/code-reviewer.md` to review correctness, coverage and docs drift.
- Use `.claude/agents/design-reviewer.md` to audit UI changes across themes.
- Use `.claude/agents/doc-writer.md` to align specs, release notes and closure tables.

## Hooks

- Keep Bash and jq available. Expect a prompt for `git push`.
- Treat the Bash guard as a check for literal live container, volume, port and unscoped Compose commands.
- Expect gofmt after Edit, Write or MultiEdit on a Go file.
- Deny Read/Edit/Write only on `./.env` in settings. A wildcard deny would also block
  `.env.example`. Leave that example readable and avoid private variants.

## File Imports

Load AGENTS.md automatically. Keep docs/DESIGN.md out of automatic imports and read it when doing UI.
