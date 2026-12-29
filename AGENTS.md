# MyShot

After changing MyShot, run `mise run test` and `mise run lint`. Once both
pass, run `mise run build` and report the result. This creates a signed
`build/MyShot.app` in the current worktree without disturbing the running app.

Run `mise run install` only when explicitly requested or after merging into
main from an updated main checkout. It replaces and launches the shared
`/Applications/MyShot.app`. The `run` and `app` aliases do the same.
