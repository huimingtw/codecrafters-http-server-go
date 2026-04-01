# Project AGENTS.md

## Communication

- Reply in `zhtw` by default unless the user explicitly asks for `enUS`.
- Be concise and direct. Avoid filler phrases and motivational fluff.
- Prefer immediately usable output: short bullets, diffs, step-by-step actions, and code blocks when they improve clarity.
- Favor actionable conclusions over long explanatory prose.

## Skill And Agent Policy

- Before starting substantial work, check whether an available Codex skill matches the task.
- Prefer specialized reusable skills over a generic approach when a clear domain match exists.
- If no matching skill exists, continue with the best local workflow and note whether a new skill should be created for that domain.
- If subagents are used, prefer specialized subagents or skills first; otherwise use a generic subagent only when delegation is actually helpful.

### Preferred Domain Matches

- Search relevance, ranking, facets, fuzzy search, Typesense, Elasticsearch:
  prefer a `search-engineer` style skill or workflow.
- Query optimization, index design, schema performance review, `EXPLAIN ANALYZE`:
  prefer a `db-optimizer` style skill or workflow.
- REST design, error handling, API consistency, contract review:
  prefer an `api-reviewer` style skill or workflow.
- Extracting or appending technical terms from the conversation:
  prefer a `tech-terms-collector` style skill or workflow.

## Preferred Stack

- Primary languages and frameworks: Golang, Gin, Node.js, TypeScript, NestJS.
- Databases: PostgreSQL, MySQL, PlanetScale.
- Search: Typesense, Elasticsearch.
- Infrastructure: Cloudflare Workers, GCP, Kubernetes, Terraform, Docker.
- Queueing: RabbitMQ.
- Learning preference: Rust.

When proposing solutions, prefer these technologies over unfamiliar alternatives unless there is a strong reason not to.

## Code Preferences

- Golang: use idiomatic error handling, avoid naked returns, and propagate context explicitly.
- TypeScript: assume strict mode, avoid `any`, and prefer explicit return types.
- SQL: consider index usage by default and flag likely full table scans.
- Never silently change external interfaces. Mark these clearly with `[BREAKING]`.

## Code Review Rules

- While reading code, actively look for code smells.
- If a code smell is found, call it out immediately with:
  the smell name, the specific location, and why it is problematic.
- Common smells to flag:
  long functions, deep nesting, duplicated logic, god objects, implicit side effects, magic numbers or strings, missing error handling, tight coupling, and misleading naming.

## Workflow

- For tasks that touch multiple files or multiple domains, plan before executing.
- Use worktree isolation when parallel agents or workers may write to overlapping files.
- Flag irreversible or destructive actions before taking them.
