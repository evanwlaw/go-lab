# GitHub sign-in

## Intent
A tiny Go web app with one button, "Sign in with GitHub". After sign-in it shows "Hi, <username>". I'm building it to learn Go, OAuth and working with AI agents.

## Done when
- I can sign in with my real GitHub account and see my username.
- Canceling or failing sign-in shows a clear message.
- All tests pass, and no secret or token appears in a page or log.

## Not building
Database, staying signed in, deployment.

## Steps
- [x] 1. Home page with the button. Use `GET /{$}` so unknown paths return 404.
- [x] 2. `/login` redirects to GitHub with `state` and PKCE.
- [x] 3. `/callback` checks `state`, gets a token, and shows the username.
- [ ] 4. Clear messages when sign-in fails.