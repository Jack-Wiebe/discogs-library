package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"discogs-library/internal/art"
	"discogs-library/internal/discogs"
	"discogs-library/internal/store"
)

// CollectionFetcher is the seam the sync function depends on, so tests can
// drive a sync without touching Discogs.
type CollectionFetcher interface {
	ListCollection(ctx context.Context) ([]discogs.Record, error)
}

// Go's mime package has no builtin mapping for woff2, so FileServer would
// label the self-hosted typefaces as application/octet-stream.
func init() {
	_ = mime.AddExtensionType(".woff2", "font/woff2")
}

// SyncFunc returns the work the manager performs on each sync: fetch every
// record, cache any covers that are missing, then atomically persist the
// snapshot. Cover art failures are deliberately non-fatal — metadata that
// arrived intact is still worth keeping, and the next sync retries the images.
func SyncFunc(client CollectionFetcher, st *store.Store, ac *art.Cache) func(context.Context) (int, error) {
	return func(ctx context.Context) (int, error) {
		records, err := client.ListCollection(ctx)
		if err != nil {
			return 0, err
		}
		if ac != nil {
			ac.Ensure(ctx, records)
		}
		if err := st.Save(&store.Snapshot{SyncedAt: time.Now().UTC(), Records: records}); err != nil {
			return 0, err
		}
		return len(records), nil
	}
}

// Config wires the HTTP layer to its collaborators.
type Config struct {
	Store   *store.Store
	Art     *art.Cache
	Manager *Manager
}

// Server serves the single library page and its small JSON API.
type Server struct {
	store  *store.Store
	art    *art.Cache
	mgr    *Manager
	tpl    *templateSet
	static fs.FS
}

// New builds the server, parsing the embedded templates and static assets.
func New(cfg Config) (*Server, error) {
	if cfg.Store == nil || cfg.Manager == nil {
		return nil, fmt.Errorf("server: Store and Manager are required")
	}

	tpl, err := parseTemplates(assets)
	if err != nil {
		return nil, err
	}
	staticFS, err := fs.Sub(assets, "static")
	if err != nil {
		return nil, fmt.Errorf("server: load static assets: %w", err)
	}

	return &Server{
		store:  cfg.Store,
		art:    cfg.Art,
		mgr:    cfg.Manager,
		tpl:    tpl,
		static: staticFS,
	}, nil
}

// Handler returns the fully routed mux.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.handleHome)
	mux.HandleFunc("GET /art/{id}", s.handleArt)
	mux.HandleFunc("GET /api/status", s.handleStatus)
	mux.HandleFunc("POST /api/sync", s.handleSync)
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(s.static))))
	return mux
}

type viewRecord struct {
	ReleaseID    int
	Artist       string
	Title        string
	Year         string
	Format       string
	Label        string
	Catno        string
	Genres       []string
	Styles       []string
	Rating       int
	PrimaryGenre string
	DiscogsURL   string
	DetailID     string
	DataYear     string
}

// primaryGenre is what a record sorts under when the user picks Genre: the
// first genre Discogs reports, with styles as a fallback for releases that
// ship no genre at all. It stays empty when neither is present, and the
// renderer puts such records at the end of the list.
func primaryGenre(genres, styles []string) string {
	if len(genres) > 0 {
		return genres[0]
	}
	if len(styles) > 0 {
		return styles[0]
	}
	return ""
}

type pageData struct {
	Records   []viewRecord
	Count     int
	SyncedAt  string
	HasSynced bool
	SyncState string
	SyncError string
	RetryInMS int64
}

func (s *Server) handleHome(w http.ResponseWriter, r *http.Request) {
	data, status, err := s.buildPage()
	if err != nil {
		http.Error(w, "library cache is unreadable", http.StatusInternalServerError)
		return
	}

	var buf bytes.Buffer
	if err := s.tpl.execute(&buf, data); err != nil {
		http.Error(w, "rendering the library failed", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_, _ = io.Copy(w, &buf)
}

func (s *Server) buildPage() (pageData, int, error) {
	var (
		data     pageData
		records  []discogs.Record
		syncedAt time.Time
	)

	snap, err := s.store.Load()
	switch {
	case err == nil:
		records = snap.Records
		syncedAt = snap.SyncedAt
	case errors.Is(err, fs.ErrNotExist):
		// First run: render the empty state and let the sync button fill it in.
	default:
		return pageData{}, 0, err
	}

	sort.SliceStable(records, func(i, j int) bool {
		ai, aj := strings.ToLower(records[i].Artist), strings.ToLower(records[j].Artist)
		if ai != aj {
			return ai < aj
		}
		return strings.ToLower(records[i].Title) < strings.ToLower(records[j].Title)
	})

	data.Records = make([]viewRecord, 0, len(records))
	for _, rec := range records {
		data.Records = append(data.Records, newViewRecord(rec))
	}

	data.Count = len(data.Records)
	if !syncedAt.IsZero() {
		data.HasSynced = true
		data.SyncedAt = syncedAt.Local().Format("Jan 02, 2006 15:04")
	}

	st := s.mgr.Status()
	data.SyncState = st.State
	data.SyncError = st.Error
	data.RetryInMS = st.RetryInMS

	return data, http.StatusOK, nil
}

func newViewRecord(rec discogs.Record) viewRecord {
	year := ""
	if rec.Year > 0 {
		year = strconv.Itoa(rec.Year)
	}

	return viewRecord{
		ReleaseID:    rec.ReleaseID,
		Artist:       rec.Artist,
		Title:        rec.Title,
		Year:         year,
		Format:       rec.Format,
		Label:        rec.Label,
		Catno:        rec.Catno,
		Genres:       rec.Genres,
		Styles:       rec.Styles,
		Rating:       rec.Rating,
		PrimaryGenre: primaryGenre(rec.Genres, rec.Styles),
		DiscogsURL:   fmt.Sprintf("https://www.discogs.com/release/%d", rec.ReleaseID),
		DetailID:     fmt.Sprintf("detail-%d", rec.ReleaseID),
		DataYear:     year,
	}
}

func (s *Server) handleArt(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 || s.art == nil {
		writePlaceholder(w)
		return
	}

	f, contentType, err := s.art.Open(id)
	if err != nil {
		writePlaceholder(w)
		return
	}
	defer f.Close()

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "public, max-age=604800")
	_, _ = io.Copy(w, f)
}

func writePlaceholder(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=60")
	_, _ = io.WriteString(w, placeholderSVG)
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.mgr.Status())
}

type syncResponse struct {
	State     string `json:"state"`
	RetryInMS int64  `json:"retry_in_ms,omitempty"`
}

func (s *Server) handleSync(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		http.Error(w, "cross-origin sync requests are refused", http.StatusForbidden)
		return
	}

	switch outcome := s.mgr.Trigger(false); outcome {
	case OutcomeCooldown:
		st := s.mgr.Status()
		w.Header().Set("Retry-After", strconv.Itoa(retryAfterSeconds(st.RetryInMS)))
		writeJSON(w, http.StatusTooManyRequests, syncResponse{
			State:     "cooldown",
			RetryInMS: st.RetryInMS,
		})
	case OutcomeJoined:
		writeJSON(w, http.StatusAccepted, syncResponse{State: "syncing"})
	default:
		writeJSON(w, http.StatusAccepted, syncResponse{State: "started"})
	}
}

// sameOrigin refuses sync requests that come from another site. Browsers send
// Origin on every cross-origin POST and Sec-Fetch-Site on every modern fetch;
// non-browser clients (curl, tests) send neither, and are allowed through.
func sameOrigin(r *http.Request) bool {
	if origin := r.Header.Get("Origin"); origin != "" {
		u, err := url.Parse(origin)
		if err != nil {
			return false
		}
		if !strings.EqualFold(u.Host, r.Host) {
			return false
		}
		if u.Scheme != requestScheme(r) {
			return false
		}
	}
	switch r.Header.Get("Sec-Fetch-Site") {
	case "", "same-origin", "none":
	default:
		return false
	}
	return true
}

func requestScheme(r *http.Request) string {
	if r.TLS != nil {
		return "https"
	}
	return "http"
}

func retryAfterSeconds(retryInMS int64) int {
	sec := (retryInMS + 999) / 1000
	if sec < 1 {
		return 1
	}
	return int(sec)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	body, err := json.Marshal(payload)
	if err != nil {
		http.Error(w, "encoding response failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}
