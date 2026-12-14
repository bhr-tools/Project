# Project

Ben's deadline app: projects, their next steps, what each asks per day (Go + SQLite + vanilla JS on bhr-tools/kit).

- Read `~/Dev/bhr-tools/Kit/CONVENTIONS.md` before changing the interface; a fix here is checked in the other apps.
- `seed/` is personal data: never push it anywhere but bhr-tools/Project.
- Go tests: `nix develop -c go test ./...`
- e2e (Playwright, screenshots in `tests/e2e/out`): `tests/e2e/run.sh`
- Before/after screenshots: `APP=Project SCRIPT=shots-project.py ~/Dev/bhr-tools/Kit/tools/run.sh <rev|WORK> <port> <dir>`
- SQL migrations (`internal/db/db.go`): never edit a published one, append a new one.
- Keys (D3): `a` new (project; a step in a project), `t` new task, `J` / `K` next / previous project, Space = step done (no `x`), `d` delete, `u` undo. Phone project page: no Back link, swipe from the left edge (kit `edgeSwipe`), the tab bar is the exit. Phone tabs: Today and Projects only (Ben, 12-14); Deadlines, Links and Guide are for a computer. Pace periods are stored on the server (setting `pace_periods`, D35).
- Offline (D30): server `Offline` + `ReadOffline`, read only; a write fails with "This needs the connection".
