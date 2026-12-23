# Go Lab

## What this repo is

I use this repo to learn Go by building small projects with AI agents. I keep each project in its own folder and use only the Go standard library.

## The workflow

| Stage | What the agent does | What I do |
| --- | --- | --- |
| Plan | Claude Code breaks the work into steps. | I approve the plan or ask for changes. |
| Build | Claude Code implements one step and writes tests. | I keep the work within the agreed scope. |
| Test | Claude Code runs `go vet ./...` and `go test ./...` in the project folder. | I check the results and run the app myself. |
| Review | Claude Code stops. Codex reviews the diff. | I read the diff and decide what needs fixing. |
| Commit | Claude Code waits for my review before moving on. | I commit the changes I accept. |

## Who does what

Claude Code builds. Codex gives me a second opinion on the diff. I approve plans and make the final call.

## Guardrails

Claude Code imports [AGENTS.md](AGENTS.md) through [CLAUDE.md](CLAUDE.md). Both agents get the same written instructions.

| Risk | What prevents it | File |
| --- | --- | --- |
| Claude Code reads or edits `.env` | Tool rule. Claude Code denies Read and Edit for `**/.env`. | `.claude/settings.json` |
| Codex accesses environment files | Tool rule. The workspace profile denies `**/.env` and `**/*.env`. | `.codex/config.toml` |
| I accidentally stage `.env` | Git ignores untracked files named `.env` by default. | `.gitignore` |
| An agent exposes secrets or uses real credentials | Written only. Agents must never read, print or log secrets or tokens. Tests use a fake GitHub server. I run the app. | `AGENTS.md` |
| An agent skips checks or builds too much at once | Written only. Plan first, test each step, run vet and tests, then stop for review. | `AGENTS.md` |

## Limits

The file rules cover specific names. Claude Code’s Read and Edit rules alone don’t block shell commands. Secrets can still appear in other files or output. Nothing here requires my approval or a Codex review before a commit.

## What the agents got wrong

I keep an [AI log](ai-log.md) of mistakes, how I caught them and what fixed them.

## Next

- Add the Go module and tests for `github-login`.
- Commit the local workflow in `.github/workflows/github-login.yml` and verify that vet and tests run on push.
