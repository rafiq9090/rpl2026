# RPL Live Score MVP

This MVP provides a Go API with session-based login, match setup, event-sourced scoring, and per-match SSE updates, plus a small React viewer/scorer interface.

## Local setup

PowerShell, from the `Live_Score_Web` folder:

```powershell
$env:RPL_ADMIN_PASS = "<choose-a-strong-admin-password>"
go -C server run ./cmd/rpl-seed --root ..\..
```

The seed command reads the tournament squad and logo assets from the parent RPL workspace. Set `RPL_SCORER_PASS` before seeding if a separate `scorer1` account is wanted; an admin can also score matches.

Start the API in one terminal:

```powershell
go -C server run ./cmd/rpl-server
```

Start the React development server in another:

```powershell
Set-Location web
npm install
npm run dev
```

Open the viewer URL (normally `http://localhost:5173/`) to follow live scores without any login. Sign in and score from the separate scorer URL `http://localhost:5173/scorer` using the configured admin credentials, then create a match. The MVP selects the first 11 seeded players for each side and starts Team A batting. Set the openers and bowler in the scorecard, then use the scorer pad: tap `0–6` for runs off bat, or pick `WD`, `NB`, `BYE`, or `LB` to add 1–6 extra runs (no-ball also accepts runs off bat). Other viewers can open the viewer URL and receive updates without refreshing.

## Match tabs

Each match opens with a Cricbuzz-style tabbed header: **Info | Live | Scorecard** and **Squads | Overs | Highlights**, with the active tab marked in green. **Live** shows the score hero, setup boxes, scorer pad (on `/scorer`), delivery history, and recent balls; **Scorecard** shows full batting/bowling/extras/fall-of-wickets tables; **Overs** and **Highlights** show ball-by-ball overs and commentary; **Squads** and **Info** show the playing XIs and match metadata. All tabs update live from the same SSE snapshot.

## Correcting deliveries

Signed-in scorers on `/scorer` can use **Delivery history** to edit or delete a recorded ball, or **Undo last event** to remove the latest scoring event. Changes replay the event log in `seq ASC` order, advance `revision`, log an audit entry, and broadcast the updated snapshot over SSE so viewers refresh with no reload. Structural continuity rules are enforced: if later deliveries depend on an edited/deleted ball, the API returns `422` with guidance to undo later balls first.

The scorer API exposes `GET /api/matches/{id}/events`, `PATCH /api/matches/{id}/events/{eventId}` (with `expectedRevision` and `patch`), `DELETE /api/matches/{id}/events/{eventId}` (with optional `expectedRevision`), and `POST /api/matches/{id}/undo`. All mutations require `X-RPL-Requested-With: 1` and `SCORER`/`ADMIN` role; stale revisions return `409 REVISION_CONFLICT`.

Useful environment variables:

- `RPL_ADMIN_USER` (default `admin`)
- `RPL_ADMIN_PASS` (required when seeding/updating the admin account)
- `RPL_SCORER_PASS` (optional; creates or updates `scorer1`)
- `RPL_DB_PATH` (default `../data/rpl_2026_27.db` when running from `server`)
- `RPL_MEDIA_DIR` (default `../data/media` when running from `server`)
- `RPL_PORT` (default `8080`)
- `RPL_ALLOWED_ORIGIN` (set the production frontend origin)

This is a development MVP, not yet the complete deployment architecture: frontend assets are served by Vite during development, and admin match setup currently uses default XIs and a Team A batting toss.
