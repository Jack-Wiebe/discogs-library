package discogs

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
)

const (
	defaultBaseURL   = "https://api.discogs.com"
	defaultUserAgent = "discogs-library/1.0"
	// perPage is the Discogs maximum for collection item requests.
	perPage = 100
	// maxPages bounds the pagination loop against a misbehaving endpoint so a
	// stale or hostile response can never spin the sync forever.
	maxPages = 500
)

// Client reads a single public Discogs collection. It is unauthenticated, so
// it sees only what any anonymous visitor to the collection page would see,
// and it inherits the 25 requests-per-minute anonymous rate limit.
type Client struct {
	baseURL    string
	username   string
	userAgent  string
	httpClient *http.Client
}

// NewClient returns a client for the named Discogs user's collection.
func NewClient(username string) *Client {
	return &Client{
		baseURL:    defaultBaseURL,
		username:   username,
		userAgent:  defaultUserAgent,
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

// endpoint builds the "collection items by folder" URL for a page of results.
func endpoint(base *url.URL, username string, page int) string {
	u := *base
	u.Path = path.Join(u.Path, "users", username, "collection", "folders", "0", "releases")
	q := u.Query()
	q.Set("page", strconv.Itoa(page))
	q.Set("per_page", strconv.Itoa(perPage))
	u.RawQuery = q.Encode()
	return u.String()
}

// ListCollection fetches every record in the user's collection, following
// pagination until the reported item total is covered.
func (c *Client) ListCollection(ctx context.Context) ([]Record, error) {
	base, err := url.Parse(c.baseURL)
	if err != nil {
		return nil, fmt.Errorf("discogs: parse base url: %w", err)
	}
	if strings.TrimSpace(c.username) == "" {
		return nil, fmt.Errorf("discogs: username is empty")
	}

	var (
		all  []release
		page = 1
	)
	for {
		var resp collectionResponse
		if err := c.getJSON(ctx, endpoint(base, c.username, page), &resp); err != nil {
			return nil, fmt.Errorf("discogs: page %d: %w", page, err)
		}
		all = append(all, resp.Releases...)

		if resp.Pagination.Items > 0 && len(all) >= resp.Pagination.Items {
			break
		}
		if resp.Pagination.Pages == 0 || page >= resp.Pagination.Pages {
			break
		}
		if page >= maxPages {
			return nil, fmt.Errorf("discogs: collection exceeded %d pages", maxPages)
		}
		page++
	}

	return recordsFrom(all), nil
}

func (c *Client) getJSON(ctx context.Context, rawURL string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json")

	res, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return fmt.Errorf("%s: %s", res.Status, strings.TrimSpace(string(body)))
	}

	dec := json.NewDecoder(res.Body)
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}
