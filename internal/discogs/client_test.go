package discogs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func loadFixture(t *testing.T) []Record {
	t.Helper()
	path := filepath.Join("testdata", "collection.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var releases []release
	if err := json.Unmarshal(raw, &releases); err != nil {
		t.Fatalf("decode fixture: %v", err)
	}
	if len(releases) == 0 {
		t.Fatal("fixture contains no releases")
	}
	return recordsFrom(releases)
}

func TestFixtureDecodesAllRecords(t *testing.T) {
	recs := loadFixture(t)
	if len(recs) != 12 {
		t.Errorf("got %d records, want 12", len(recs))
	}
}

func TestRecordMapping(t *testing.T) {
	recs := loadFixture(t)

	var got *Record
	for i := range recs {
		if recs[i].Title == "Night Harbor" {
			got = &recs[i]
			break
		}
	}
	if got == nil {
		t.Fatal("expected fixture record not found")
	}

	if want := "The Lanterns"; got.Artist != want {
		t.Errorf("Artist = %q, want %q", got.Artist, want)
	}
	if len(got.Artists) != 1 || got.Artists[0] != "The Lanterns" {
		t.Errorf("Artists = %v, want [The Lanterns]", got.Artists)
	}
	if got.Year != 1974 {
		t.Errorf("Year = %d, want 1974", got.Year)
	}
	if got.Label != "Meridian" {
		t.Errorf("Label = %q, want %q", got.Label, "Meridian")
	}
	if got.Catno != "MRD-1001" {
		t.Errorf("Catno = %q, want %q", got.Catno, "MRD-1001")
	}
	if got.ReleaseID != 9000001 {
		t.Errorf("ReleaseID = %d, want 9000001", got.ReleaseID)
	}
	if got.InstanceID != 9100001 {
		t.Errorf("InstanceID = %d, want 9100001", got.InstanceID)
	}
	if got.Format != "2×Vinyl, LP, Album" {
		t.Errorf("Format = %q, want %q", got.Format, "2×Vinyl, LP, Album")
	}
	if !contains(got.Genres, "Rock") {
		t.Errorf("Genres = %v, want to contain Rock", got.Genres)
	}
	if !contains(got.Styles, "Art Rock") {
		t.Errorf("Styles = %v, want to contain Art Rock", got.Styles)
	}
	if got.CoverURL == "" {
		t.Error("CoverURL is empty")
	}
	if got.ResourceURL != "https://api.discogs.com/releases/9000001" {
		t.Errorf("ResourceURL = %q, want %q", got.ResourceURL, "https://api.discogs.com/releases/9000001")
	}

	want := time.Date(2026, time.January, 15, 10, 0, 0, 0, time.FixedZone("", -8*3600))
	if !got.DateAdded.Equal(want) {
		t.Errorf("DateAdded = %v, want %v", got.DateAdded, want)
	}
}

func TestArtistDisplayJoinsCollaborators(t *testing.T) {
	recs := loadFixture(t)

	var got *Record
	for i := range recs {
		if recs[i].Title == "Salt Flats" {
			got = &recs[i]
			break
		}
	}
	if got == nil {
		t.Fatal("expected fixture record not found")
	}
	if want := "Cinder Vale & June Atlas"; got.Artist != want {
		t.Errorf("Artist = %q, want %q", got.Artist, want)
	}
	if len(got.Artists) != 2 {
		t.Errorf("Artists = %v, want 2 entries", got.Artists)
	}
}

func TestEveryRecordMapsCleanly(t *testing.T) {
	recs := loadFixture(t)
	for i, r := range recs {
		if r.ReleaseID == 0 {
			t.Errorf("record %d (%s): ReleaseID is 0", i, r.Title)
		}
		if r.Title == "" {
			t.Errorf("record %d: empty Title", i)
		}
		if r.Artist == "" {
			t.Errorf("record %d: empty Artist", i)
		}
		if r.DateAdded.IsZero() {
			t.Errorf("record %d (%s): DateAdded did not parse", i, r.Title)
		}
		if r.ResourceURL == "" {
			t.Errorf("record %d (%s): ResourceURL is empty", i, r.Title)
		}

		for _, msg := range parseRuleViolations(r) {
			t.Errorf("record %d (%s): %s", i, r.Title, msg)
		}
	}
}

// parseRuleViolations reports every place a record still carries the raw janky
// metadata Discogs ships: surrounding whitespace on any field, or a trailing
// "(12)" disambiguation on an artist name.
func parseRuleViolations(r Record) []string {
	var out []string

	if s := strings.TrimSpace(r.Title); s != r.Title {
		out = append(out, "Title has surrounding whitespace")
	}
	if s := strings.TrimSpace(r.Artist); s != r.Artist {
		out = append(out, "Artist has surrounding whitespace")
	}
	if r.Artist != cleanArtist(r.Artist) {
		out = append(out, "Artist still carries a disambiguation suffix")
	}
	for _, name := range r.Artists {
		if name != cleanArtist(name) {
			out = append(out, "artist entry "+name+" still carries a disambiguation suffix")
		}
	}
	for _, group := range [][]string{r.Genres, r.Styles} {
		for _, s := range group {
			if s == "" || s != strings.TrimSpace(s) {
				out = append(out, "genre/style value is blank or untrimmed")
			}
		}
	}
	return out
}

func contains(hay []string, needle string) bool {
	for _, s := range hay {
		if s == needle {
			return true
		}
	}
	return false
}
