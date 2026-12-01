package discogs

import (
	"regexp"
	"strings"
	"time"
)

// artistSuffix matches the disambiguation number Discogs appends to artists it
// has to tell apart ("Sam Smith (12)"). A bare "(3)" is stripped too, leaving a
// name that would otherwise display as nothing. Titles are allowed to end the
// same way, so this is only ever applied to artist names.
var artistSuffix = regexp.MustCompile(`\s*\(\d+\)$`)

// cleanArtist normalises an artist name for display, sort and search: it drops
// the surrounding whitespace Discogs sometimes ships and the "(12)" it uses to
// separate same-named artists.
func cleanArtist(s string) string {
	return strings.TrimSpace(artistSuffix.ReplaceAllString(strings.TrimSpace(s), ""))
}

// trimAll cleans a list of metadata values, dropping anything that is blank
// once trimmed and preserving the original order.
func trimAll(ss []string) []string {
	if len(ss) == 0 {
		return nil
	}
	out := make([]string, 0, len(ss))
	for _, s := range ss {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// Record is the domain shape persisted by the store and rendered by the UI.
// It is deliberately the flat, display-ready projection of a Discogs collection
// item: everything the page needs is resolved at sync time so the detail view
// never has to reach out to the network again.
type Record struct {
	ReleaseID   int       `json:"release_id"`
	InstanceID  int64     `json:"instance_id"`
	Artist      string    `json:"artist"`
	Artists     []string  `json:"artists"`
	Title       string    `json:"title"`
	Year        int       `json:"year,omitempty"`
	Format      string    `json:"format,omitempty"`
	Label       string    `json:"label,omitempty"`
	Catno       string    `json:"catno,omitempty"`
	Genres      []string  `json:"genres,omitempty"`
	Styles      []string  `json:"styles,omitempty"`
	Rating      int       `json:"rating,omitempty"`
	DateAdded   time.Time `json:"date_added"`
	CoverURL    string    `json:"cover_url,omitempty"`
	ResourceURL string    `json:"resource_url,omitempty"`
}

// collectionResponse mirrors the Discogs "collection items by folder" payload.
type collectionResponse struct {
	Pagination pagination `json:"pagination"`
	Releases   []release  `json:"releases"`
}

type pagination struct {
	Page    int `json:"page"`
	Pages   int `json:"pages"`
	PerPage int `json:"per_page"`
	Items   int `json:"items"`
}

type release struct {
	ID               int              `json:"id"`
	InstanceID       int64            `json:"instance_id"`
	DateAdded        string           `json:"date_added"`
	Rating           int              `json:"rating"`
	BasicInformation basicInformation `json:"basic_information"`
}

type basicInformation struct {
	ID          int      `json:"id"`
	ResourceURL string   `json:"resource_url"`
	Thumb       string   `json:"thumb"`
	CoverImage  string   `json:"cover_image"`
	Title       string   `json:"title"`
	Year        int      `json:"year"`
	Formats     []format `json:"formats"`
	Labels      []label  `json:"labels"`
	Artists     []artist `json:"artists"`
	Genres      []string `json:"genres"`
	Styles      []string `json:"styles"`
}

type format struct {
	Name         string   `json:"name"`
	Qty          string   `json:"qty"`
	Descriptions []string `json:"descriptions"`
}

type label struct {
	Name  string `json:"name"`
	Catno string `json:"catno"`
}

type artist struct {
	Name string `json:"name"`
	Join string `json:"join"`
}

func recordsFrom(releases []release) []Record {
	out := make([]Record, 0, len(releases))
	for _, r := range releases {
		out = append(out, newRecord(r))
	}
	return out
}

func newRecord(r release) Record {
	bi := r.BasicInformation
	artists := presentNames(bi.Artists)

	rec := Record{
		ReleaseID:   bi.ID,
		InstanceID:  r.InstanceID,
		Artist:      joinArtists(bi.Artists),
		Artists:     artists,
		Title:       strings.TrimSpace(bi.Title),
		Year:        bi.Year,
		Format:      formatString(bi.Formats),
		Label:       firstName(bi.Labels),
		Catno:       firstCatno(bi.Labels),
		Genres:      trimAll(bi.Genres),
		Styles:      trimAll(bi.Styles),
		Rating:      r.Rating,
		CoverURL:    firstNonEmpty(bi.CoverImage, bi.Thumb),
		ResourceURL: strings.TrimSpace(bi.ResourceURL),
	}
	if rec.ReleaseID == 0 {
		rec.ReleaseID = r.ID
	}
	if t, err := time.Parse(time.RFC3339, r.DateAdded); err == nil {
		rec.DateAdded = t
	}
	return rec
}

// joinArtists renders collaborators the way Discogs does, honouring the join
// string each artist carries for the artist that follows it.
func joinArtists(as []artist) string {
	as = present(as)
	var b strings.Builder
	for i, a := range as {
		if i > 0 {
			sep := strings.TrimSpace(as[i-1].Join)
			if sep == "" {
				sep = ","
			}
			b.WriteByte(' ')
			b.WriteString(sep)
			b.WriteByte(' ')
		}
		b.WriteString(a.Name)
	}
	return b.String()
}

func presentNames(as []artist) []string {
	as = present(as)
	if len(as) == 0 {
		return nil
	}
	names := make([]string, 0, len(as))
	for _, a := range as {
		names = append(names, a.Name)
	}
	return names
}

func present(as []artist) []artist {
	out := make([]artist, 0, len(as))
	for _, a := range as {
		if n := cleanArtist(a.Name); n != "" {
			a.Name = n
			out = append(out, a)
		}
	}
	return out
}

// formatString renders "2×Vinyl, LP, Album" from Discogs format entries.
func formatString(fs []format) string {
	if len(fs) == 0 {
		return ""
	}
	out := make([]string, 0, len(fs))
	for _, f := range fs {
		name := strings.TrimSpace(f.Name)
		if name == "" {
			continue
		}
		if qty := strings.TrimSpace(f.Qty); qty != "" && qty != "1" {
			name = qty + "\u00d7" + name
		}
		parts := make([]string, 0, 1+len(f.Descriptions))
		parts = append(parts, name)
		for _, d := range f.Descriptions {
			if d = strings.TrimSpace(d); d != "" {
				parts = append(parts, d)
			}
		}
		out = append(out, strings.Join(parts, ", "))
	}
	return strings.Join(out, ", ")
}

func firstName(ls []label) string {
	for _, l := range ls {
		if n := strings.TrimSpace(l.Name); n != "" {
			return n
		}
	}
	return ""
}

func firstCatno(ls []label) string {
	for _, l := range ls {
		if c := strings.TrimSpace(l.Catno); c != "" {
			return c
		}
	}
	return ""
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return ""
}
