// Package art caches Discogs cover images on local disk. Snapshotting them at
// sync time means the browser never has to reach i.discogs.com, the page loads
// instantly over the LAN, and a URL that has since expired still renders.
package art

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"discogs-library/internal/discogs"
)

const (
	// workers caps concurrent cover downloads so a sync stays polite and well
	// inside Discogs' anonymous rate limit.
	workers = 3
	// sniffLen is how many bytes are read to identify a cover's content type.
	sniffLen = 512
	// userAgent identifies us to Discogs' image CDN.
	userAgent = "discogs-library/1.0"
)

// Cache stores covers in a directory, one file per release ID.
type Cache struct {
	dir    string
	client *http.Client
}

// New returns a cache rooted at dir.
func New(dir string) *Cache {
	return &Cache{
		dir:    dir,
		client: &http.Client{Timeout: 20 * time.Second},
	}
}

// Path is where a cover for the given release is (or would be) cached.
func (c *Cache) Path(releaseID int) string {
	return filepath.Join(c.dir, strconv.Itoa(releaseID))
}

// Ensure downloads every cover that is not already cached. Individual
// failures are counted rather than fatal: a record whose image could not be
// fetched simply falls back to the placeholder at render time, and the next
// sync retries it. It never returns an error — losing cover art must not fail
// an otherwise good sync.
func (c *Cache) Ensure(ctx context.Context, records []discogs.Record) (fetched, failed int) {
	if err := os.MkdirAll(c.dir, 0o755); err != nil {
		for _, rec := range records {
			if strings.TrimSpace(rec.CoverURL) != "" && rec.ReleaseID != 0 {
				failed++
			}
		}
		return 0, failed
	}

	var (
		mu  sync.Mutex
		wg  sync.WaitGroup
		sem = make(chan struct{}, workers)
	)

	for _, rec := range records {
		if ctx.Err() != nil {
			break
		}
		cover := strings.TrimSpace(rec.CoverURL)
		if cover == "" || rec.ReleaseID == 0 {
			continue
		}
		if c.has(rec.ReleaseID) {
			continue
		}

		wg.Add(1)
		go func(id int, url string) {
			defer wg.Done()

			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-sem }()

			err := c.download(ctx, id, url)

			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				failed++
			} else {
				fetched++
			}
		}(rec.ReleaseID, cover)
	}

	wg.Wait()
	return fetched, failed
}

// Open returns the cached cover and its sniffed content type. The error
// satisfies errors.Is(err, fs.ErrNotExist) when no cover has been cached.
func (c *Cache) Open(releaseID int) (*os.File, string, error) {
	f, err := os.Open(c.Path(releaseID))
	if err != nil {
		return nil, "", err
	}

	var buf [sniffLen]byte
	n, _ := io.ReadFull(f, buf[:])
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		_ = f.Close()
		return nil, "", err
	}
	return f, http.DetectContentType(buf[:n]), nil
}

func (c *Cache) has(releaseID int) bool {
	fi, err := os.Stat(c.Path(releaseID))
	return err == nil && fi.Size() > 0
}

func (c *Cache) download(ctx context.Context, releaseID int, url string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)

	res, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("art: %s", res.Status)
	}

	tmp, err := os.CreateTemp(c.dir, ".cover-*.tmp")
	if err != nil {
		return fmt.Errorf("art: create temp file: %w", err)
	}
	tmpName := tmp.Name()
	committed := false
	defer func() {
		if !committed {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := io.Copy(tmp, res.Body); err != nil {
		return fmt.Errorf("art: read cover: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("art: close cover: %w", err)
	}
	if err := os.Rename(tmpName, c.Path(releaseID)); err != nil {
		return fmt.Errorf("art: store cover: %w", err)
	}
	committed = true
	return nil
}
