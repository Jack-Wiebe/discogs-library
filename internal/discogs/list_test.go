package discogs

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync/atomic"
	"testing"
)

// stubCollection serves a paginated Discogs collection response and records
// every request it receives.
type stubCollection struct {
	t        *testing.T
	perPage  int
	titles   []string
	requests atomic.Int32
	uaSeen   atomic.Bool
}

func (s *stubCollection) handler(w http.ResponseWriter, r *http.Request) {
	s.requests.Add(1)
	if r.Header.Get("User-Agent") != "" {
		s.uaSeen.Store(true)
	}

	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}
	if q.Get("per_page") == "" {
		s.t.Error("request is missing per_page")
	}
	if r.URL.Path != "/users/test-user/collection/folders/0/releases" {
		s.t.Errorf("unexpected path %q", r.URL.Path)
	}

	start := (page - 1) * s.perPage
	end := start + s.perPage
	if start > len(s.titles) {
		start = len(s.titles)
	}
	if end > len(s.titles) {
		end = len(s.titles)
	}

	releases := make([]release, 0, end-start)
	for i := start; i < end; i++ {
		releases = append(releases, release{
			ID:         i + 1,
			InstanceID: int64(i + 1),
			DateAdded:  "2026-01-02T03:04:05-08:00",
			BasicInformation: basicInformation{
				ID:          i + 1,
				ResourceURL: fmt.Sprintf("https://api.discogs.com/releases/%d", i+1),
				CoverImage:  fmt.Sprintf("https://i.discogs.com/%d.jpg", i+1),
				Title:       s.titles[i],
				Year:        1970 + i,
			},
		})
	}

	pages := (len(s.titles) + s.perPage - 1) / s.perPage
	if pages < 1 {
		pages = 1
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(collectionResponse{
		Pagination: pagination{
			Page:    page,
			Pages:   pages,
			PerPage: s.perPage,
			Items:   len(s.titles),
		},
		Releases: releases,
	})
}

func newStubClient(t *testing.T, perPage int, titles []string) (*Client, *stubCollection) {
	t.Helper()
	stub := &stubCollection{t: t, perPage: perPage, titles: titles}
	srv := httptest.NewServer(http.HandlerFunc(stub.handler))
	t.Cleanup(srv.Close)

	c := NewClient("test-user")
	c.baseURL = srv.URL
	return c, stub
}

func TestListCollectionPaginatesUntilComplete(t *testing.T) {
	titles := []string{"A", "B", "C", "D", "E", "F", "G"}
	c, stub := newStubClient(t, 3, titles)

	recs, err := c.ListCollection(context.Background())
	if err != nil {
		t.Fatalf("ListCollection: %v", err)
	}
	if len(recs) != len(titles) {
		t.Fatalf("got %d records, want %d", len(recs), len(titles))
	}
	for i, want := range titles {
		if recs[i].Title != want {
			t.Errorf("record %d title = %q, want %q", i, recs[i].Title, want)
		}
	}
	if got := stub.requests.Load(); got != 3 {
		t.Errorf("made %d requests, want 3", got)
	}
	if !stub.uaSeen.Load() {
		t.Error("requests are missing a User-Agent header")
	}
}

func TestListCollectionSinglePage(t *testing.T) {
	c, stub := newStubClient(t, 100, []string{"Only"})

	recs, err := c.ListCollection(context.Background())
	if err != nil {
		t.Fatalf("ListCollection: %v", err)
	}
	if len(recs) != 1 {
		t.Fatalf("got %d records, want 1", len(recs))
	}
	if got := stub.requests.Load(); got != 1 {
		t.Errorf("made %d requests, want 1", got)
	}
}

func TestListCollectionErrorStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "slow down", http.StatusTooManyRequests)
	}))
	t.Cleanup(srv.Close)

	c := NewClient("test-user")
	c.baseURL = srv.URL

	if _, err := c.ListCollection(context.Background()); err == nil {
		t.Fatal("expected an error for HTTP 429, got nil")
	}
}

func TestListCollectionHonoursContextCancellation(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	t.Cleanup(func() { close(release); srv.Close() })

	c := NewClient("test-user")
	c.baseURL = srv.URL

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.ListCollection(ctx); err == nil {
		t.Fatal("expected a context error, got nil")
	}
}

func TestBaseURLBuildsCorrectEndpoint(t *testing.T) {
	u, err := url.Parse("https://api.discogs.com")
	if err != nil {
		t.Fatal(err)
	}
	if got := endpoint(u, "test-user", 4); got != "https://api.discogs.com/users/test-user/collection/folders/0/releases?page=4&per_page=100" {
		t.Errorf("endpoint = %q", got)
	}
}
