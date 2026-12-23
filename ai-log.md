# AI log

This project is a small website with a "Sign in with GitHub" button. It is written in Go, a programming language, and built step by step with AI agents: tools that plan, write and test code. This log records mistakes the agents made, how they were caught and how they were fixed.

## A test that passed but proved nothing (2026-12-23)

- **What I asked for:** A timeout (a limit on how long the app waits for GitHub), with tests.
- **What the AI got wrong:** The timeout worked, but its test passed without it. The fake GitHub server's empty reply also failed sign-in.
- **Why it mattered:** Someone could remove the timeout unnoticed, leaving users stuck.
- **How it was caught:** A separate AI reviewer read the tests.
- **The fix:** The fake now sends a valid reply, so without a timeout, the test fails.
- **What I do differently now:** After the AI writes a test, I have it delete the code being tested and run the test again. If the test still passes, it's useless.
