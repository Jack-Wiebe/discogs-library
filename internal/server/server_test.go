package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"discogs-library/internal/art"
	"discogs-library/internal/discogs"
	"discogs-library/internal/store"
)

func testRecords() []discogs.Record {
	return []discogs.Record{
		{
			ReleaseID:   101,
			Artist:      "Big Thief",
			Artists:     []string{"Big Thief"},
			Title:       "Dragon New Warm Mountain I Believe In You",
			Year:        2022,
			Format:      "2×Vinyl, LP, Album",
			Label:       "4AD",
			Catno:       "4AD0408LP",
			Genres:      []string{"Rock"},
			Styles:      []string{"Indie Rock"},
			Rating:      4,
			DateAdded:   time.Date(2026, time.November, 27, 22, 0, 0, 0, time.UTC),
			CoverURL:    "https://i.discogs.com/101.jpg",
			ResourceURL: "https://api.discogs.com/releases/101",
		},
		{
			ReleaseID: 102,
			Artist:    "beabadoobee",
			Artists:   []string{"beabadoobee"},
			Title:     "Beatopia",
			Year:      2022,
			DateAdded: time.Date(2026, time.January, 5, 9, 0, 0, 0, time.UTC),
		},
		{
			ReleaseID: 103,
			Artist:    "Khruangbin & Leon Bridges",
			Artists:   []string{"Khruangbin", "Leon Bridges"},
			Title:     "Texas Sun",
			Year:      2020,
			Genres:    []string{"Funk / Soul"},
			DateAdded: time.Date(2025, time.December, 1, 9, 0, 0, 0, time.UTC),
		},
	}
}

type testEnv struct {
	server *Server
	store  *store.Store
	art    *art.Cache
	mgr    *Manager
}

func newTestEnv(t *testing.T, doSync func(context.Context) (int, error), opts Options) *testEnv {
	t.Helper()
	dir := t.TempDir()

	st := store.New(filepath.Join(dir, "collection.json"))
	ac := art.New(filepath.Join(dir, "art"))
	if doSync == nil {
		doSync = func(context.Context) (int, error) { return 0, nil }
	}
	mgr := NewManager(doSync, opts)

	srv, err := New(Config{Store: st, Art: ac, Manager: mgr})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return &testEnv{server: srv, store: st, art: ac, mgr: mgr}
}

func (e *testEnv) prime(t *testing.T, recs []discogs.Record, at time.Time) {
	t.Helper()
	if err := e.store.Save(&store.Snapshot{SyncedAt: at, Records: recs}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	e.mgr.Prime(at, len(recs))
}

func (e *testEnv) get(t *testing.T, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	e.server.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestHomeRendersEveryRecord(t *testing.T) {
	env := newTestEnv(t, nil, Options{})
	env.prime(t, testRecords(), time.Now().UTC())

	rec := env.get(t, "/")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("Content-Type = %q, want text/html", ct)
	}

	body := rec.Body.String()
	for _, want := range []string{
		"Dragon New Warm Mountain I Believe In You",
		"Beatopia",
		"Khruangbin &amp; Leon Bridges",
		"4AD0408LP",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page is missing %q", want)
		}
	}

	if got := strings.Count(body, `<li class="card"`); got != 3 {
		t.Errorf("rendered %d cards, want 3", got)
	}
	if !strings.Contains(body, `data-artist="Big Thief"`) {
		t.Error("cards are missing sort data attributes")
	}
	if !strings.Contains(body, `src="/art/101"`) {
		t.Error("page does not reference the local art cache")
	}
	if strings.Contains(body, "i.discogs.com") {
		t.Error("page leaks a Discogs image URL; art must come from /art/")
	}
	if !strings.Contains(body, "<b>3</b> records") {
		t.Error("footer record count is missing")
	}
	if !strings.Contains(body, "Last refreshed") {
		t.Error("footer last-refreshed line is missing")
	}
}

func TestHomeRendersEmptyStateWhenNothingIsCached(t *testing.T) {
	env := newTestEnv(t, nil, Options{})

	rec := env.get(t, "/")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Nothing synced yet") {
		t.Error("empty state message is missing")
	}
	if !strings.Contains(body, "Not yet refreshed") {
		t.Error("unrefreshed footer line is missing")
	}
	if strings.Contains(body, `<li class="card"`) {
		t.Error("unexpected records rendered with an empty cache")
	}
}

func TestHomeSortsArtistsCaseInsensitively(t *testing.T) {
	env := newTestEnv(t, nil, Options{})
	env.prime(t, testRecords(), time.Now().UTC())

	body := env.get(t, "/").Body.String()

	// Case-sensitively "Big Thief" would sort before "beabadoobee" ('B' < 'b'),
	// so the library order proves the collation is case-insensitive.
	first := strings.Index(body, `data-artist="beabadoobee"`)
	second := strings.Index(body, `data-artist="Big Thief"`)
	if first < 0 || second < 0 {
		t.Fatalf("could not locate both cards (beabadoobee=%d, Big Thief=%d)", first, second)
	}
	if first > second {
		t.Errorf("beabadoobee appears after Big Thief (%d > %d); want case-insensitive order", first, second)
	}
}

func TestHomeExposesFourSortKeysWithoutDateAdded(t *testing.T) {
	env := newTestEnv(t, nil, Options{})
	env.prime(t, testRecords(), time.Now().UTC())

	body := env.get(t, "/").Body.String()

	if got := strings.Count(body, `class="key"`); got != 4 {
		t.Errorf("rendered %d sort keys, want 4 (Artist, Title, Year, Genre)", got)
	}
	if !strings.Contains(body, `data-sort="genre"`) {
		t.Error("sort bar is missing the Genre key")
	}
	if strings.Contains(body, `data-sort="date"`) || strings.Contains(body, `>Added</button>`) {
		t.Error("sort bar still offers Added; date-added sorting was removed")
	}
}

func TestCardsCarryGenreAndDropDateAdded(t *testing.T) {
	env := newTestEnv(t, nil, Options{})
	env.prime(t, testRecords(), time.Now().UTC())

	body := env.get(t, "/").Body.String()

	if !strings.Contains(body, `data-genre="Rock"`) {
		t.Error("cards are missing the data-genre sort attribute")
	}
	if !strings.Contains(body, `data-genre=""`) {
		t.Error("records without a genre must still render a data-genre attribute")
	}
	if strings.Contains(body, "data-date=") {
		t.Error("cards still carry data-date; date-added was removed from the UI")
	}
}

func TestDetailDialogTradesDateAddedForReleaseYear(t *testing.T) {
	env := newTestEnv(t, nil, Options{})
	env.prime(t, testRecords(), time.Now().UTC())

	body := env.get(t, "/").Body.String()

	if !strings.Contains(body, "<dt>Released</dt><dd>2022</dd>") {
		t.Error("facts row is missing the release year")
	}
	if strings.Contains(body, "<dt>Added</dt>") {
		t.Error("facts row still reports when a record was added")
	}
	if strings.Contains(body, "<span>2022</span>") {
		t.Error("release year still sits in the inline metadata line; it belongs in the facts row")
	}
	if !strings.Contains(body, "<span>2×Vinyl, LP, Album</span>") {
		t.Error("inline metadata line lost its format")
	}
}

func TestCardsGroupTheArtworkAboveAnInfoPanel(t *testing.T) {
	env := newTestEnv(t, nil, Options{})
	env.prime(t, testRecords(), time.Now().UTC())

	body := env.get(t, "/").Body.String()

	if got := strings.Count(body, `<span class="card__info">`); got != 3 {
		t.Fatalf("rendered %d info panels, want 3", got)
	}
	iPanel := strings.Index(body, `<span class="card__info">`)
	iArtist := strings.Index(body, `class="card__artist"`)
	iTitle := strings.Index(body, `class="card__title"`)
	iYear := strings.Index(body, `class="card__year"`)
	if !(iPanel < iArtist && iArtist < iTitle && iTitle < iYear) {
		t.Errorf("info panel does not wrap artist/title/year in order (%d, %d, %d, %d)",
			iPanel, iArtist, iTitle, iYear)
	}
}

func TestCoverImagesAreNotCropped(t *testing.T) {
	env := newTestEnv(t, nil, Options{})

	css := env.get(t, "/static/app.css").Body.String()
	if strings.Contains(css, "object-fit: cover") {
		t.Error("cover art is still cropped with object-fit: cover; the artwork must render in full")
	}
	if !strings.Contains(css, "height: auto") {
		t.Error("cover art is missing height:auto, so it cannot keep its natural aspect ratio")
	}
}

func TestBrandIsDiscogsLibrary(t *testing.T) {
	env := newTestEnv(t, nil, Options{})
	env.prime(t, testRecords(), time.Now().UTC())

	body := env.get(t, "/").Body.String()

	if !strings.Contains(body, "<title>Discogs Library</title>") {
		t.Error("page title must read Discogs Library")
	}
	if !strings.Contains(body, `brand__model">Discogs</span>`) ||
		!strings.Contains(body, `brand__name">Library</span>`) {
		t.Error("masthead must read Discogs Library")
	}
	if strings.Contains(body, "SX-70") {
		t.Error("SX-70 was a misnomer and should be gone from the page")
	}
}

func TestSyncButtonSitsInFooterNextToLastRefresh(t *testing.T) {
	env := newTestEnv(t, nil, Options{})
	env.prime(t, testRecords(), time.Now().UTC())

	body := env.get(t, "/").Body.String()

	iHeader := strings.Index(body, "</header>")
	iSync := strings.Index(body, `id="sync"`)
	iRefreshed := strings.Index(body, `id="synced"`)

	if iSync < 0 {
		t.Fatal("sync button is missing")
	}
	if iRefreshed < 0 {
		t.Fatal("last-refreshed marker is missing")
	}
	if iSync < iHeader {
		t.Error("sync button is still in the control panel; it belongs in the footer")
	}
	if iSync < iRefreshed {
		t.Error("sync button must sit after Last refreshed")
	}
	if got := strings.Count(body, `id="sync"`); got != 1 {
		t.Errorf("rendered %d sync buttons, want 1", got)
	}
}

// cssRules returns every rule block the given selector opens, so a property
// that only exists inside a media query is still discoverable.
func cssRules(t *testing.T, css, selector string) []string {
	t.Helper()
	needle := selector + " {"
	var out []string
	for i := 0; ; {
		j := strings.Index(css[i:], needle)
		if j < 0 {
			break
		}
		start := i + j
		end := strings.Index(css[start:], "}")
		if end < 0 {
			break
		}
		out = append(out, css[start:start+end+1])
		i = start + end + 1
	}
	if len(out) == 0 {
		t.Fatalf("app.css has no rule for selector %q", selector)
	}
	return out
}

func TestMobileListKeepsArtistAndTitleInTheThumbnailBand(t *testing.T) {
	env := newTestEnv(t, nil, Options{})

	css := env.get(t, "/static/app.css").Body.String()

	var found bool
	for _, rule := range cssRules(t, css, `html[data-view="list"] .card__well`) {
		if strings.Contains(rule, "grid-row: 1 / span 2") {
			found = true
		}
	}
	if !found {
		t.Error("the thumbnail must span both list rows, otherwise the title drops below its band on mobile")
	}
}

func TestSortBarStaysOnOneHorizontalLine(t *testing.T) {
	env := newTestEnv(t, nil, Options{})

	css := env.get(t, "/static/app.css").Body.String()
	if !strings.Contains(cssRules(t, css, ".sortbar")[0], "flex-wrap: nowrap") {
		t.Error("the sort bar must not wrap, or the record count drifts onto its own line on mobile")
	}

	body := env.get(t, "/").Body.String()
	if !strings.Contains(body, `class="count__unit"`) {
		t.Error("the word 'records' needs a wrapper so it can be hidden at narrow widths")
	}
}

// The keys container must stay on one line so the sort bar scrolls sideways on
// narrow screens. A stale duplicate rule that redeclares it with flex-wrap: wrap
// comes later in the file and silently wins, stacking the keys instead.
func TestSortKeysDoNotWrap(t *testing.T) {
	env := newTestEnv(t, nil, Options{})

	css := env.get(t, "/static/app.css").Body.String()
	rules := cssRules(t, css, ".sortbar__keys")

	for _, rule := range rules {
		if strings.Contains(rule, "flex-wrap: wrap") {
			t.Errorf(".sortbar__keys must not wrap: %s", rule)
		}
	}
	if !strings.Contains(rules[0], "flex-wrap: nowrap") {
		t.Errorf(".sortbar__keys must be nowrap: %s", rules[0])
	}
}

// Sorting by genre inserts a divider before each genre run. In grid view it has
// to own a whole row of its own, or cards flow around it like an extra card.
func TestGenreBandSpansTheFullRow(t *testing.T) {
	env := newTestEnv(t, nil, Options{})

	css := env.get(t, "/static/app.css").Body.String()
	if !strings.Contains(cssRules(t, css, `html[data-view="grid"] .genre-band`)[0], "grid-column: 1 / -1") {
		t.Error("the genre divider must span every column, or grid view scatters cards around it")
	}
}

// Bands only exist for the genre sort. They are built at runtime, so the only
// guard is the sortKey() gate in app.js that decides whether to emit them.
func TestGenreBandsOnlyRenderWhenSortingByGenre(t *testing.T) {
	env := newTestEnv(t, nil, Options{})

	js := env.get(t, "/static/app.js").Body.String()
	if !strings.Contains(js, `"genre-band"`) {
		t.Error(`app.js never creates the "genre-band" divider`)
	}
	if !strings.Contains(js, `sortKey() === "genre"`) {
		t.Error("genre bands must be gated on sortKey() === \"genre\", or they show up for every sort")
	}
	// One call site rebuilds them on sort, the other refreshes them when search
	// empties a genre — without the second, a filtered-out group leaves its
	// heading sitting above nothing.
	if n := strings.Count(js, "syncBands();"); n < 2 {
		t.Errorf("syncBands() has %d call sites, want at least 2 (rebuild + filter)", n)
	}
}

// A record with no release year renders an empty .card__year, which the :empty
// rule hides. If the year track is `auto` it then collapses to nothing, the fr
// text tracks swallow the freed space, and that row's title starts ~14px to the
// right of every other row — visible as leading whitespace on the album name.
func TestListRowYearColumnDoesNotCollapse(t *testing.T) {
	env := newTestEnv(t, nil, Options{})

	css := env.get(t, "/static/app.css").Body.String()
	rule := cssRules(t, css, `html[data-view="list"] .card__hit`)[0]

	const prop = "grid-template-columns:"
	i := strings.Index(rule, prop)
	if i < 0 {
		t.Fatalf("list row rule has no %s: %s", prop, rule)
	}
	value := rule[i+len(prop):]
	if j := strings.Index(value, ";"); j >= 0 {
		value = value[:j]
	}
	tracks := splitTracks(strings.TrimSpace(value))
	if len(tracks) != 4 {
		t.Fatalf("grid-template-columns = %q, want 4 tracks", strings.TrimSpace(value))
	}
	if tracks[3] == "auto" {
		t.Error("the year track must be a fixed width, or rows without a year push their titles right")
	}
}

// splitTracks splits a grid-template-columns value into its tracks. Tracks are
// separated by whitespace; the commas inside minmax() / repeat() belong to those
// functions and must not split anything.
func splitTracks(s string) []string {
	var out []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
		case ' ', '\t', '\n':
			if depth == 0 && i > start {
				out = append(out, s[start:i])
				start = i + 1
			} else if depth == 0 {
				start = i + 1
			}
		}
	}
	if depth == 0 && start < len(s) {
		out = append(out, strings.TrimSpace(s[start:]))
	}
	return out
}

func TestHomeSurfacesLastSyncFailure(t *testing.T) {
	env := newTestEnv(t, func(context.Context) (int, error) {
		return 0, context.DeadlineExceeded
	}, Options{Cooldown: 0, Timeout: time.Second})
	env.prime(t, testRecords(), time.Now().UTC())

	if got := env.mgr.Trigger(false); got != OutcomeStarted {
		t.Fatalf("Trigger = %v, want started", got)
	}
	waitFor(t, env.mgr)

	body := env.get(t, "/").Body.String()
	if !strings.Contains(body, "Last sync failed") {
		t.Error("failed sync is not reported in the footer")
	}
	if !strings.Contains(body, "<b>3</b> records") {
		t.Error("a failed sync must not discard the previously rendered library")
	}
}

func TestArtServesCachedCover(t *testing.T) {
	env := newTestEnv(t, nil, Options{})
	path := env.art.Path(101)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte{0xFF, 0xD8, 0xFF, 0xE0, 1, 2, 3}, 0o644); err != nil {
		t.Fatal(err)
	}

	rec := env.get(t, "/art/101")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/jpeg" {
		t.Errorf("Content-Type = %q, want image/jpeg", ct)
	}
	if rec.Body.Len() != 7 {
		t.Errorf("body length = %d, want 7", rec.Body.Len())
	}
}

func TestArtFallsBackToPlaceholder(t *testing.T) {
	env := newTestEnv(t, nil, Options{})

	for _, path := range []string{"/art/999999", "/art/not-a-number"} {
		rec := env.get(t, path)
		if rec.Code != http.StatusOK {
			t.Errorf("%s status = %d, want 200 (a broken image would be noise)", path, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "image/svg+xml") {
			t.Errorf("%s Content-Type = %q, want image/svg+xml", path, ct)
		}
		if !strings.Contains(rec.Body.String(), "<svg") {
			t.Errorf("%s body is not the placeholder SVG", path)
		}
	}
}

func TestStatusEndpointReportsManagerState(t *testing.T) {
	env := newTestEnv(t, nil, Options{})
	env.prime(t, testRecords(), time.Date(2026, 11, 28, 8, 30, 0, 0, time.UTC))

	rec := env.get(t, "/api/status")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}

	var st Status
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if st.State != StateIdle {
		t.Errorf("State = %q, want %q", st.State, StateIdle)
	}
	if st.Count != 3 {
		t.Errorf("Count = %d, want 3", st.Count)
	}
	if st.SyncedAt == nil {
		t.Error("SyncedAt is missing")
	}
}

func post(t *testing.T, env *testEnv, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/sync", nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	env.server.Handler().ServeHTTP(rec, req)
	return rec
}

func TestSyncAcceptsSameOriginRequest(t *testing.T) {
	var calls int
	env := newTestEnv(t, func(context.Context) (int, error) { calls++; return 1, nil }, Options{Cooldown: time.Hour})

	rec := post(t, env, nil)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202", rec.Code)
	}

	var resp syncResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.State != "started" {
		t.Errorf("state = %q, want started", resp.State)
	}

	waitFor(t, env.mgr)
	if calls != 1 {
		t.Errorf("doSync ran %d times, want 1", calls)
	}
}

func TestSyncAcceptsBrowserOriginMatchingHost(t *testing.T) {
	env := newTestEnv(t, nil, Options{Cooldown: time.Hour})

	req := httptest.NewRequest(http.MethodPost, "/api/sync", nil)
	req.Header.Set("Origin", "http://"+req.Host)
	req.Header.Set("Sec-Fetch-Site", "same-origin")

	rec := httptest.NewRecorder()
	env.server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusAccepted {
		t.Errorf("status = %d, want 202", rec.Code)
	}
}

func TestSyncRefusesCrossOriginRequests(t *testing.T) {
	cases := map[string]map[string]string{
		"foreign origin":   {"Origin": "http://evil.example"},
		"cross-site fetch": {"Sec-Fetch-Site": "cross-site"},
		"scheme mismatch":  {"Origin": "https://" + "example.com"},
	}

	for name, headers := range cases {
		t.Run(name, func(t *testing.T) {
			env := newTestEnv(t, nil, Options{Cooldown: time.Hour})
			rec := post(t, env, headers)
			if rec.Code != http.StatusForbidden {
				t.Errorf("status = %d, want 403", rec.Code)
			}
		})
	}
}

func TestSyncRefusesRequestInsideCooldown(t *testing.T) {
	env := newTestEnv(t, func(context.Context) (int, error) { return 1, nil }, Options{Cooldown: time.Hour})

	if rec := post(t, env, nil); rec.Code != http.StatusAccepted {
		t.Fatalf("first sync status = %d, want 202", rec.Code)
	}
	waitFor(t, env.mgr)

	rec := post(t, env, nil)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status inside cooldown = %d, want 429", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Error("429 is missing Retry-After")
	}
	var resp syncResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.State != "cooldown" {
		t.Errorf("state = %q, want cooldown", resp.State)
	}
}

func TestSyncJoinsAnInFlightRun(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})

	env := newTestEnv(t, func(context.Context) (int, error) {
		close(entered)
		<-release
		return 1, nil
	}, Options{Cooldown: time.Hour})

	if rec := post(t, env, nil); rec.Code != http.StatusAccepted {
		t.Fatalf("first status = %d, want 202", rec.Code)
	}
	<-entered

	rec := post(t, env, nil)
	if rec.Code != http.StatusAccepted {
		t.Errorf("second status = %d, want 202", rec.Code)
	}
	var resp syncResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.State != "syncing" {
		t.Errorf("state = %q, want syncing", resp.State)
	}

	close(release)
	waitFor(t, env.mgr)
}

func TestStaticAssetsAreServed(t *testing.T) {
	env := newTestEnv(t, nil, Options{})

	wantType := map[string]string{
		"/static/app.css":                    "text/css",
		"/static/app.js":                     "text/javascript",
		"/static/fonts.css":                  "text/css",
		"/static/fonts/fraunces-latin.woff2": "font/woff2",
	}

	for path, want := range wantType {
		rec := env.get(t, path)
		if rec.Code != http.StatusOK {
			t.Errorf("%s status = %d, want 200", path, rec.Code)
			continue
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, want) {
			t.Errorf("%s Content-Type = %q, want %q", path, ct, want)
		}
		if rec.Body.Len() == 0 {
			t.Errorf("%s served an empty body", path)
		}
	}
}

func TestUnknownPathReturnsNotFound(t *testing.T) {
	env := newTestEnv(t, nil, Options{})
	if rec := env.get(t, "/nope"); rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}

type stubFetcher struct {
	records []discogs.Record
	err     error
	calls   int
}

func (s *stubFetcher) ListCollection(context.Context) ([]discogs.Record, error) {
	s.calls++
	return s.records, s.err
}

func TestSyncFuncPersistsFetchedRecords(t *testing.T) {
	dir := t.TempDir()
	st := store.New(filepath.Join(dir, "collection.json"))
	ac := art.New(filepath.Join(dir, "art"))
	fetcher := &stubFetcher{records: testRecords()}

	count, err := SyncFunc(fetcher, st, ac)(context.Background())
	if err != nil {
		t.Fatalf("sync: %v", err)
	}
	if count != 3 {
		t.Errorf("count = %d, want 3", count)
	}

	snap, err := st.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(snap.Records) != 3 {
		t.Errorf("snapshot holds %d records, want 3", len(snap.Records))
	}
	if snap.SyncedAt.IsZero() {
		t.Error("snapshot has no sync time")
	}
}

func TestSyncFuncLeavesExistingCacheWhenFetchFails(t *testing.T) {
	dir := t.TempDir()
	st := store.New(filepath.Join(dir, "collection.json"))

	good := &stubFetcher{records: testRecords()}
	if _, err := SyncFunc(good, st, nil)(context.Background()); err != nil {
		t.Fatalf("prime sync: %v", err)
	}
	before, err := st.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	bad := &stubFetcher{err: context.DeadlineExceeded}
	if _, err := SyncFunc(bad, st, nil)(context.Background()); err == nil {
		t.Fatal("expected the fetch failure to propagate")
	}

	after, err := st.Load()
	if err != nil {
		t.Fatalf("Load after failure: %v", err)
	}
	if len(after.Records) != len(before.Records) {
		t.Errorf("failed sync changed the cache from %d to %d records",
			len(before.Records), len(after.Records))
	}
	if !after.SyncedAt.Equal(before.SyncedAt) {
		t.Errorf("failed sync changed the sync time from %v to %v", before.SyncedAt, after.SyncedAt)
	}
}

func TestHomeFailsLoudlyOnUnreadableCache(t *testing.T) {
	env := newTestEnv(t, nil, Options{})
	if err := os.WriteFile(env.store.Path(), []byte("{corrupt"), 0o644); err != nil {
		t.Fatal(err)
	}

	rec := env.get(t, "/")
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500 for an unreadable cache", rec.Code)
	}
}
