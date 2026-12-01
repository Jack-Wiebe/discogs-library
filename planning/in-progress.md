# In progress

## T-5 · Move the entrypoint to the repo root

Status: implemented, awaiting confirmation
Branch: `main`, HEAD `798772d`

### Decisions (user-confirmed)

- `main.go` and `main_test.go` move out of `cmd/server/` to the repo root, so `go run .` works from the main directory. The user runs from the root and does not want the `cmd/` layout.
- Move the live snapshot `cmd/server/data/` → `./data/` so the default `-data ./data` finds the 69 records and 69 covers with no resync.
- Delete the stale `cmd/server/server.exe` (11.5 MB, gitignored) so `cmd/` disappears entirely.
- Do **not** add an upward `.env` walk — with `main.go` at the root, cwd and `.env` coincide on every launch.

### Cause

`loadDotEnv(".env")` resolves against the process working directory. Launched from `cmd/server` there was no `.env`, so the server refused to start with `DISCOGS_USER is not set`. The file was never missing — the lookup was cwd-dependent.

### Plan (approved)

1. Move `cmd/server/main.go` → `./main.go`, `cmd/server/main_test.go` → `./main_test.go`. Package stays `package main`; imports unchanged; `internal/` stays importable because that rule is rooted at the module root, not the package.
2. Move `cmd/server/data/` → `./data/`.
3. Delete `cmd/server/server.exe`, then the empty `cmd/`.
4. `.gitignore`: drop `/cmd/server/data/` (path gone), keep `/data/`, `.env`, `*.exe`.
5. The fatal now prints the absolute path it searched.
6. Doc comments follow the binary: `Command server` → `Command discogs-library`, `DISCOGS_USER=alice ./server` → `go run .`.

### History

- Moves and deletions done with filesystem operations only — no git commands run. Git reports the two `.go` files as deletions plus untracked additions; staging will record them as renames.
- `gofmt -l .`, `go vet ./...`, `go build ./...` clean; **74 tests** pass, root package now reported as `discogs-library` instead of `discogs-library/cmd/server`.
- `go run .` from the repo root serves on 127.0.0.1:8104 and logs `for "jack.b.wiebe"` — loaded from `.env`.
- Negative: `.env` absent → exit code **1** with `DISCOGS_USER is not set: add it to C:\Users\Jack\Documents\workspace\Go\discogs-library\.env (see .env.example) or export it`.
- Data intact after the move: `./data/collection.json` plus 69 covers; `./data/` correctly ignored.

---

## T-4 · Move DISCOGS_USER out of source into .env

Status: implemented, awaiting confirmation
Branch: `main` (no commits yet)

### Decisions (user-confirmed)

- Load `.env` with a stdlib reader inside `main.go` — not a shell-only setup, and not a `godotenv` dependency (module has stayed dependency-free).
- Scrub the username from `internal/discogs/list_test.go` too, so no trace of the account remains in the repo.
- Ship a committed `.env.example`, since `.env` itself is ignored.
- **Replace `testdata/collection.json` with a synthetic fixture.** Discovered mid-commit: the file was raw Discogs output of the user's real collection — 70/70 release_ids matching the live snapshot, 85 KB of dates, ratings and cover URLs. Gitignoring it was not an option (CI runs `go test ./...` on a fresh clone), so the fixture was rebuilt instead. The ~13 artist/title strings in `types_test.go`, `server_test.go` and `store_test.go` stay — a few sample values, not a collection dump.

### Plan (approved)

**Slice 1 — loader (TDD).** `cmd/server/main_test.go` red on `undefined: loadDotEnv`, then `loadDotEnv(path string)` in `cmd/server/main.go`: reads a file if present, splits on `\n`, skips blanks and `#`, `strings.Cut` on `=`, ignores lines with no key, and **does not override variables already set**. Takes a path rather than reading `"./env"` implicitly — that is what makes it testable without `t.Chdir`, which does not arrive until Go 1.24. Per-line `TrimSpace` also strips the `\r` Windows leaves behind.

**Slice 2 — de-hardcode.** Flag default `"jack.b.wiebe"` → `""`; `loadDotEnv(".env")` runs **before** `flag.String`, because flag defaults are evaluated at that call rather than at `Parse`; then `log.Fatal` if still empty. Precedence: explicit `-user` > environment > `.env` > fatal. The message is deliberately ASCII — the first draft used an em dash and rendered as mojibake on a Windows codepage console.

**Slice 3 — config files.** `.gitignore` gains `/cmd/server/data/` (the root-only `/data/` missed the copy created when the server runs from `cmd/server`) and `.env` matched exactly, so `.env.example` stays tracked. New `.env.example` documents the key; local `.env` holds the real value.

### History

- Red→green on the 4 loader tests; `list_test.go` fixtures now use `test-user`.
- `gofmt -l .`, `go vet ./...`, `node --check app.js` clean; **74 tests** across 5 packages (`cmd/server` 4 · `art` 8 · `discogs` 17 · `server` 38 · `store` 7).
- Live boot from repo root: `Discogs library listening on 127.0.0.1:8103 for "jack.b.wiebe"` — loaded from `.env`, absent from source.
- Negative: `.env` renamed away → exit code **1** with `DISCOGS_USER is not set: add it to .env (see .env.example) or export it`, rather than booting an empty library.
- `jack.b.wiebe` now returns no hits from repo-wide search (`.env` is excluded by the ignore rule).
- `git check-ignore` confirms `.env` and `cmd/server/data/` ignored, `.env.example` not.

---

## T-3 · Genre section dividers when sorting by genre

Status: implemented, awaiting confirmation
Branch: `main` (no commits yet)

### Decisions (user-confirmed)

- Section divider bands (not per-card tags, not a stronger Genre key).
- Dividers read the genre name only — no counts, because a count goes stale the moment search filters the group.
- Fold in the stale duplicate `.sortbar__keys` rule found while researching.

### Plan (approved)

**Slice 1 — stale sortbar rule.** `app.css` had two `.sortbar__keys` rules: `267` set `flex-wrap: nowrap; min-width: 0` (what Slice F intended) and `269` redeclared it with `flex-wrap: wrap`, winning by source order, so the keys stacked inside a `.sortbar` that is `nowrap` + `overflow-x: auto`. Deleted `269`.

**Slice 2 — dividers.** `app.css`, `app.js`, `server_test.go` only — no Go, template, or data changes.

- Markup is JS-generated: `<li class="genre-band" data-genre="Rock">Rock</li>`, set via `textContent` so the `&` in *Folk, World, & Country* is safe. Plain `<li>` keeps `#records` a valid `<ul>`.
- `app.js` gains `clearBands()`, `rebuildList()` (replaces the tail of `applySort()`), and `syncBands()`. A band is emitted before the first card of each **non-empty** genre run, and never for another sort key. Empty genres get no divider — they still sort last, unlabelled, rather than inventing a heading term.
- `syncBands()` hides a divider unless at least one visible card shares its `data-genre`; called from both `rebuildList()` and `applyFilter()` so search never strands a heading. `chooseSort()` and boot needed no changes.
- CSS: mono, uppercase, `--amber` (same language as `.chip--genre` already in the dialog); `grid-column: 1 / -1` in grid view, tighter padding in list view, `:first-child` zeroes the leading gap. The global `[hidden] { display: none !important }` rule covers hiding.

**Tests** — `TestSortKeysDoNotWrap` · `TestGenreBandSpansTheFullRow` · `TestGenreBandsOnlyRenderWhenSortingByGenre` (plus a `syncBands()` call-site count so the filter path stays wired).

### History

- Red→green on all three tests.
- `gofmt -l .`, `go vet ./...`, `go test ./... -count=1` green (55 tests); `node --check app.js` clean.
- **Headless-Chrome CDP smoke, 7/7 pass** against the live 69-record sync:
  - Genre sort inserts 9 dividers, first child of `#records`, each immediately followed by a card whose `data-genre` matches; no divider for an empty genre.
  - Grid divider spans the row: grid 1316.2px vs band 1316.1px, left delta 0 — confirms `grid-column: 1 / -1` resolves correctly under `repeat(auto-fill, …)`, the one thing source tests could not prove.
  - Artist sort leaves 0 dividers.
  - Search "abba" → 1 record, exactly 1 divider (Rock), and no hidden divider is left keeping records on screen; no-match → 0 dividers, `#shown` 0; cleared → 69 records, 9 dividers.
  - Descending genre order works (bands follow the reversed runs).
  - **List titles share one left edge: min = max = 624.7px, spread 0** — independent confirmation of the T-2 year-column fix.
  - Sort keys stay on one row at 400px (keys 26px = key 26px).
  - List divider spans the full width (1316.2 vs 1316.2, delta 0).

---

## T-2 · List-view year column alignment (bug)

Status: implemented, awaiting confirmation
Branch: `main` (no commits yet)

### Diagnosis

List view gives each row its own grid with `grid-template-columns: 54px minmax(140px,1.1fr) minmax(0,1.6fr) auto`. The 4th track is `auto`, sized by `.card__year`. Undated records render `""` there, `.card__year:empty { display: none }` removes the item, the `auto` track collapses to 0, and the two `fr` tracks swallow the freed ~33px — so that row's title starts ~14px right of every other row, which reads as leading whitespace on the album name.

Exactly 2 of 69 records are undated, and they are precisely the two reported: **ABBA — Greatest Hits** and **Frank Ocean — Channel Orange**. The other 67 all carry a year and share one alignment.

Confirmed it is a layout gap, not a data problem: all three snapshots (fixture, live sync, `cmd/server/data`) decoded as UTF-8 have **zero** strings with edge whitespace on any field.

### Plan (approved)

- Fix — one line in `internal/server/static/app.css`: 4th track `auto` → `44px`, so every row uses an identical column template whether or not a year exists. `44px` fits a 4-digit year at 12px mono (~33px); `text-align: right` already pins it to the row edge.
- Test — `TestListRowYearColumnDoesNotCollapse` in `internal/server/server_test.go`, plus a `splitTracks` helper (tracks are whitespace-separated; commas inside `minmax()` must not split). Red on `auto`, green on `44px`.
- Out of scope by user decision: the general artist→title gap, and any change to artist column sizing.

### History

- Red→green verified by temporarily reverting the CSS: red reports `the year track must be a fixed width, or rows without a year push their titles right`; green passes.
- `gofmt -l .`, `go vet ./...`, `go test ./... -count=1` all green (52 tests).
- Live smoke: served `app.css` carries `... minmax(0, 1.6fr) 44px;`; page renders exactly 2 empty `.card__year` spans (ABBA, Frank Ocean) and 67 dated ones.

---

## T-1 · UI + parsing pass over the SX-70 card design

Status: implemented, awaiting confirmation
Branch: `main` (no commits yet)

### Approved plan

Batch of display/parsing changes agreed after the first end-to-end smoke test.

**Acceptance criteria**

- A. Parse rules — `internal/discogs/types.go`: strip trailing ` (N)` disambiguation from artist names; `TrimSpace` every metadata string (Title, Genres, Styles, CoverURL, ResourceURL; Format/Label/Catno/artists already clean).
- B. Sort keys — remove `Added`; add `Genre`. Order: Artist · Title · Year · Genre. Cards carry `data-genre`, drop `data-date`. `viewRecord` loses `Added`/`DataDate`, gains `PrimaryGenre` (Genres[0]; blank sorts last).
- C. Detail dialog — inline line becomes Format · Label · Catno; `.facts` becomes `Rated`, `Released` (`Added` removed, release year takes its slot). Grid card year line unchanged.
- D. Cover art — uncropped (`width:100%; height:auto`, no `aspect-ratio`, no inset shadow, no hover zoom). New `.card__info` span holds artist/title/year as a visible panel below the art; `display:contents` in list mode.
- E. Brand — "SX-70 Library" → "Discogs Library" (template, `<title>`, `cmd/server` log + comment, `app.css` header). Sync button moves from `.controls` into `.spec` immediately after `#synced`, with a compact variant. IDs unchanged, `app.js` untouched.
- F. Mobile — list row: thumbnail gets `grid-row: 1 / span 2` so artist + title stay as two tight lines *inside* the 46px band instead of the title falling below it. Sortbar: `nowrap` at narrow widths, `clamp()` sizing, `.count` no-wrap, word "records" hidden below ~420px.

**Explicitly rejected / out of scope**
- Genre sort uses only the first genre (user-confirmed), not alphabetically-first-of-all.
- Mobile list row is *not* a single horizontal line (user chose two tight lines in the band).
- `date_added` remains in the persisted data model (`store`/`discogs` tests depend on it); only UI/sort usage is removed.
- `(N)` stripping is artists-only; titles may legitimately end in `(2)`.

**Test approach** — red-green TDD slices A→F; `gofmt -l .`, `go vet ./...`, `go test ./...` after each; CI runs `go build ./...` + `go test ./... -race -count=1`. Final manual smoke covers uncropped covers, dialog facts, 4 sort keys, footer sync button, mobile list band.

**Likely files/seams**
`internal/discogs/types.go` · `internal/discogs/types_test.go` (new) · `internal/server/server.go` · `internal/server/templates/collection.html` · `internal/server/static/{app.css,app.js}` · `internal/server/server_test.go` · `cmd/server/main.go`

**Risks** — `(N)` stripping changes sort *and* search keys (intended); multi-genre records bucket under first genre; removing `Added` + adding `Genre` is width-neutral, so the mobile count-line fix rests entirely on Slice F's responsive sizing.

### Slices

| Slice | Scope | State |
|---|---|---|
| A | parse rules | completed |
| B | sort keys | completed |
| C | detail dialog | completed |
| D | bare art + info panel | completed |
| E | brand + footer sync button | completed |
| F | mobile layout | completed |

### History

- A–F implemented in red-green order; each slice's new test was written first and confirmed red, then made green. `gofmt -l .`, `go vet ./...`, `go test ./... -count=1` green after every slice; `node --check` on `app.js` green after B.
- Live smoke test against the real Discogs API: 69 records synced (the API itself reports `items=69` — the earlier duplicate copy is gone from the collection, not a code change), 69/69 covers cached, page renders 0 `SX-70`, 4 sort keys, 69 `data-genre` with 0 empty, 0 `data-date`, 69 `.card__info` panels, `<dt>Released</dt>` present / `<dt>Added</dt>` absent, sync button after `</header>` and after `#synced`, `app.css` has 0 `object-fit: cover`.
- Slice F final tweak: `border-radius: 4px` restored on the list-mode `.card__well` (the grid rule's `4px 4px 0 0` would otherwise square the list thumb's bottom corners).
