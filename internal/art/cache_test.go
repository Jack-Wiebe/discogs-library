package art

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"discogs-library/internal/discogs"
)

var (
	jpegBytes = []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 0x4A, 0x46, 0x49, 0x46, 0x00, 0x01}
	pngBytes  = []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D}
)

func record(id int, cover string) discogs.Record {
	return discogs.Record{ReleaseID: id, Title: "Record", CoverURL: cover}
}

func newCache(t *testing.T) (*Cache, string) {
	t.Helper()
	dir := t.TempDir()
	return New(dir), dir
}

func TestEnsureDownloadsCoversIntoCache(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write(jpegBytes)
	}))
	t.Cleanup(srv.Close)

	c, _ := newCache(t)
	recs := []discogs.Record{record(11, srv.URL+"/a.jpg"), record(22, srv.URL+"/b.jpg")}

	fetched, failed := c.Ensure(context.Background(), recs)
	if fetched != 2 || failed != 0 {
		t.Errorf("Ensure = (%d fetched, %d failed), want (2, 0)", fetched, failed)
	}
	if hits.Load() != 2 {
		t.Errorf("server saw %d requests, want 2", hits.Load())
	}
	for _, id := range []int{11, 22} {
		f, _, err := c.Open(id)
		if err != nil {
			t.Fatalf("Open(%d): %v", id, err)
		}
		got, _ := io.ReadAll(f)
		f.Close()
		if string(got) != string(jpegBytes) {
			t.Errorf("cover %d bytes = %v, want %v", id, got, jpegBytes)
		}
	}
}

func TestEnsureSkipsCoversAlreadyCached(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = w.Write(jpegBytes)
	}))
	t.Cleanup(srv.Close)

	c, _ := newCache(t)
	recs := []discogs.Record{record(1, srv.URL+"/a.jpg")}

	if _, failed := c.Ensure(context.Background(), recs); failed != 0 {
		t.Fatal("first Ensure reported a failure")
	}
	if got := hits.Load(); got != 1 {
		t.Errorf("first Ensure made %d requests, want 1", got)
	}

	fetched, _ := c.Ensure(context.Background(), recs)
	if fetched != 0 {
		t.Errorf("second Ensure fetched %d, want 0", fetched)
	}
	if got := hits.Load(); got != 1 {
		t.Errorf("second Ensure re-downloaded; server saw %d requests, want 1", got)
	}
}

func TestEnsureIgnoresRecordsWithoutCoverURL(t *testing.T) {
	c, dir := newCache(t)

	fetched, failed := c.Ensure(context.Background(), []discogs.Record{
		record(1, ""),
		record(2, "   "),
	})
	if fetched != 0 || failed != 0 {
		t.Errorf("Ensure = (%d, %d), want (0, 0)", fetched, failed)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("cache dir holds %d files, want 0", len(entries))
	}
}

func TestEnsureContinuesPastIndividualFailures(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bad.jpg" {
			http.Error(w, "gone", http.StatusNotFound)
			return
		}
		_, _ = w.Write(jpegBytes)
	}))
	t.Cleanup(srv.Close)

	c, _ := newCache(t)
	recs := []discogs.Record{
		record(1, srv.URL+"/bad.jpg"),
		record(2, srv.URL+"/good.jpg"),
	}

	fetched, failed := c.Ensure(context.Background(), recs)
	if fetched != 1 || failed != 1 {
		t.Errorf("Ensure = (%d fetched, %d failed), want (1, 1)", fetched, failed)
	}
	if f, _, err := c.Open(2); err != nil {
		t.Errorf("successful cover was not cached: %v", err)
	} else {
		f.Close()
	}
	if _, _, err := c.Open(1); err == nil {
		t.Error("failed cover should not be cached")
	}
}

func TestEnsureHonoursCancellation(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = w.Write(jpegBytes)
	}))
	t.Cleanup(srv.Close)

	c, _ := newCache(t)
	recs := []discogs.Record{record(1, srv.URL+"/a.jpg")}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	c.Ensure(ctx, recs)
	if hits.Load() != 0 {
		t.Errorf("cancelled Ensure made %d requests, want 0", hits.Load())
	}
}

func TestEnsureRespectsConcurrencyLimit(t *testing.T) {
	var inflight, peak atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		now := inflight.Add(1)
		for {
			old := peak.Load()
			if now <= old || peak.CompareAndSwap(old, now) {
				break
			}
		}
		time.Sleep(40 * time.Millisecond)
		inflight.Add(-1)
		_, _ = w.Write(jpegBytes)
	}))
	t.Cleanup(srv.Close)

	c, _ := newCache(t)
	recs := make([]discogs.Record, 12)
	for i := range recs {
		recs[i] = record(i+1, fmt.Sprintf("%s/%d.jpg", srv.URL, i+1))
	}

	fetched, failed := c.Ensure(context.Background(), recs)
	if fetched != 12 || failed != 0 {
		t.Errorf("Ensure = (%d fetched, %d failed), want (12, 0)", fetched, failed)
	}
	if got := peak.Load(); got > 3 {
		t.Errorf("peak concurrency = %d, want at most 3", got)
	}
	if got := inflight.Load(); got != 0 {
		t.Errorf("%d downloads still in flight", got)
	}
}

func TestOpenMissingCoverReturnsNotExist(t *testing.T) {
	c, _ := newCache(t)

	_, _, err := c.Open(999)
	if err == nil {
		t.Fatal("expected an error for a missing cover")
	}
	if !os.IsNotExist(err) {
		t.Errorf("error = %v, want a not-exist error", err)
	}
}

func TestOpenReportsContentType(t *testing.T) {
	c, _ := newCache(t)

	if err := os.WriteFile(c.Path(7), pngBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	f, ct, err := c.Open(7)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer f.Close()

	if ct != "image/png" {
		t.Errorf("content type = %q, want image/png", ct)
	}
}
