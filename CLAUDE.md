# klauds

## Go development

Before any Go coding, review, debugging, troubleshooting, or setup task, load the `samber/cc-skills-golang@golang-how-to` skill first — it routes to whichever other Go skills the task needs.

The Go port follows [docs/plans/multiplatform.md](docs/plans/multiplatform.md): flat `internal/` packages per domain,
manual constructor injection, cobra without viper, no cobra on the router path. Checks: `make test lint vuln tidy`.

## Git workflow

GitHub Flow: never commit to `main`; branch from it, open a PR with a conventional-commit title, squash-merge when `ci` is
green. A new workflow that must gate merges is called from `.github/workflows/ci.yml` and added to the `needs` of its `ci` job.
