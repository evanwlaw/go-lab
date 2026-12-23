- Small Go learning projects, one per folder. Standard library only.
- Plan first. Build one step at a time, then stop for my review.
- Every step has tests. Run `go vet ./...` and `go test ./...` before saying it's done.
- Tests use a fake GitHub server, never real credentials.
- Never read, print, or log secrets or tokens.
- I run the app myself. Don't start it with real credentials.
- Add to `ai-log.md` only when I ask. Put new entries first and copy the existing format: a plain-English title with the date, then the same six bullets. Explain technical terms on first use and keep each entry under 120 words.

- Each project has a PLAN.md. Read it first. Build only the next unchecked step, with tests. Tick it off when the tests pass, then stop for my review. Don't change the Intent, Done when or Not building sections unless I ask.
- After each step, before stopping for my review, have a separate reviewer agent check the code and tests, including whether any test would still pass if the code it checks were broken. Fix real problems and tell me what it found.
