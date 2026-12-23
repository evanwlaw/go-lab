# Go Lab

## What this repo is

I use this repo to learn Go by building small projects with AI agents. I keep each project in its own folder and use only the Go standard library.

## Projects

### GitHub sign-in

[`github-login`](github-login/) is a small web app with one button, "Sign in with GitHub". After you sign in, it shows `Hi, <username>`. It uses GitHub's OAuth web flow with a `state` check and PKCE, which protect the sign-in from being forged or intercepted. The [plan](github-login/PLAN.md) lists what it does and what I left out.

To run it, you need Go 1.27.5 or later and a GitHub account.

1. [Register an OAuth app on GitHub](https://github.com/settings/developers) with the callback URL `http://localhost:8080/callback`.
2. Create `github-login/.env` with the app's client ID and secret. Git ignores this file.

   ```sh
   GITHUB_CLIENT_ID=your-client-id
   GITHUB_CLIENT_SECRET=your-client-secret
   ```

3. Start the app from the `github-login` folder. Go doesn't read `.env` files itself, so this command loads it first.

   ```sh
   (set -a; source .env; set +a; go run .)
   ```

4. Open <http://localhost:8080>.

To run the tests, use `go test ./...` in the same folder. They use a fake GitHub server, so they need no credentials.

## The workflow

| Stage | What the agent does | What I do |
| --- | --- | --- |
| Plan | Claude Code breaks the work into steps. | I approve the plan or ask for changes. |
| Build | Claude Code implements one step and writes tests. | I keep the work within the agreed scope. |
| Test | Claude Code runs `go vet ./...` and `go test ./...` in the project folder. | I check the results and run the app myself. |
| Review | A separate reviewer agent checks the code and tests. Claude Code fixes real problems, reports what the reviewer found and stops. | I review the result and decide what else needs fixing. |
| Commit | Claude Code commits and pushes when I ask. GitHub Actions then runs vet and the tests again. | I decide what gets committed and when. |

## Who does what

Claude Code builds. A separate agent, [`security-reviewer`](.claude/agents/security-reviewer.md), checks its work and can only read files, not change them. Codex is also set up for a second opinion. I approve plans and make the final call.

## Guardrails

Claude Code imports [AGENTS.md](AGENTS.md) through [CLAUDE.md](CLAUDE.md). Claude Code and Codex get the same written instructions.

| Risk | What prevents it | File |
| --- | --- | --- |
| Claude Code reads or edits `.env` | Tool rule. Claude Code denies Read and Edit for `**/.env`. | `.claude/settings.json` |
| Codex accesses environment files | Tool rule. The workspace profile denies `**/.env` and `**/*.env`. | `.codex/config.toml` |
| I accidentally stage `.env` | Git ignores untracked files named `.env` by default. | `.gitignore` |
| An agent exposes secrets or uses real credentials | Written only. Agents must never read, print or log secrets or tokens. Tests use a fake GitHub server. I run the app. | `AGENTS.md` |
| An agent skips checks or builds too much at once | Written only. Plan first, test each step, run vet and tests, get an agent review, then stop for mine. | `AGENTS.md` |

## Limits

The file rules cover specific names. Claude Code’s Read and Edit rules alone don’t block shell commands. Secrets can still appear in other files or output. Nothing here enforces my approval or an agent review before a commit. GitHub Actions runs after a push, so it reports a failure but doesn’t block it.

## What the agents got wrong

I keep an [AI log](ai-log.md) of mistakes, how they were caught and what fixed them. Here is one example.

### A test that couldn't fail

When you sign in, the app asks GitHub who you are and waits for an answer. If no answer comes within 10 seconds, it stops waiting and shows an error, so you aren't stuck on a loading page. That cutoff is called a timeout.

The AI wrote a test that should fail if the timeout ever stops working. To check the test, the AI removed the timeout from a copy of the app's code and ran the test again. It still passed, so it was useless.

| | App has a timeout | App has no timeout |
| --- | --- | --- |
| Old test | Passes | Passes (wrong) |
| Fixed test | Passes | Fails (correct) |

The tests use a small test server in place of GitHub. In this test, the server waited, then sent back nothing. So even with no timeout in the app, sign-in still failed, and the test counted that as a pass.

A separate AI agent, `security-reviewer`, first spotted this by reading the test. After [the fix](https://github.com/evanwlaw/go-lab/commit/42a717c1e2e19f12591370a837f0d8664e197aff), the server waits, then sends a valid answer.

The app has its timeout, so the fixed test passes today. If someone removes the timeout, the test fails and warns me.
