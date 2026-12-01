package discogs

import (
	"strings"
	"testing"
)

func baseRelease() release {
	return release{
		ID:         1001,
		InstanceID: 42,
		DateAdded:  "2026-01-02T03:04:05Z",
		BasicInformation: basicInformation{
			ID:          1001,
			ResourceURL: "https://api.discogs.com/releases/1001",
			CoverImage:  " https://i.discogs.com/1001.jpeg ",
			Thumb:       "https://i.discogs.com/1001-thumb.jpeg",
			Title:       "  Beauty's Pride  ",
			Year:        1974,
			Artists:     []artist{{Name: " The Band ", Join: " & "}},
			Genres:      []string{" Rock "},
			Styles:      []string{" Pop Rock", "Funk "},
			Labels:      []label{{Name: " Tamla ", Catno: " T 54086 "}},
			Formats:     []format{{Name: " Vinyl ", Qty: "2", Descriptions: []string{" LP "}}},
		},
	}
}

func TestArtistNamesLoseTheirDisambiguationSuffix(t *testing.T) {
	cases := map[string]string{
		"Sam Smith (12)":            "Sam Smith",
		"Joseph (15)":               "Joseph",
		"NEON (14)":                 "NEON",
		"Atmosphere (2)":            "Atmosphere",
		"Run For Cover Records (2)": "Run For Cover Records",
		"Artist (Remix)":            "Artist (Remix)",
		"Artist (2020)":             "Artist",
		"Plain Artist":              "Plain Artist",
	}

	for in, want := range cases {
		if got := cleanArtist(in); got != want {
			t.Errorf("cleanArtist(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCleanArtistStripsAnyTrailingNumberButNothingElse(t *testing.T) {
	keep := map[string]string{
		"Artist (Remix)":         "Artist (Remix)",
		"Artist (feat. Someone)": "Artist (feat. Someone)",
		"Band (deluxe)":          "Band (deluxe)",
		"  Padded Name (3)  ":    "Padded Name",
	}
	for in, want := range keep {
		if got := cleanArtist(in); got != want {
			t.Errorf("cleanArtist(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRecordStripsSuffixFromEveryArtistReference(t *testing.T) {
	r := baseRelease()
	r.BasicInformation.Artists = []artist{
		{Name: "Sam Smith (12)", Join: " feat. "},
		{Name: "JD (2)", Join: ""},
	}

	rec := newRecord(r)

	if rec.Artist != "Sam Smith feat. JD" {
		t.Errorf("Artist = %q, want %q", rec.Artist, "Sam Smith feat. JD")
	}
	want := []string{"Sam Smith", "JD"}
	if len(rec.Artists) != len(want) {
		t.Fatalf("Artists = %q, want %q", rec.Artists, want)
	}
	for i, w := range want {
		if rec.Artists[i] != w {
			t.Errorf("Artists[%d] = %q, want %q", i, rec.Artists[i], w)
		}
	}
}

func TestArtistThatReducesToNothingIsDropped(t *testing.T) {
	r := baseRelease()
	r.BasicInformation.Artists = []artist{{Name: "Real Band", Join: " & "}, {Name: "(3)", Join: ""}}

	rec := newRecord(r)
	if rec.Artist != "Real Band" {
		t.Errorf("Artist = %q, want %q", rec.Artist, "Real Band")
	}
	if len(rec.Artists) != 1 {
		t.Errorf("Artists = %q, want exactly one entry", rec.Artists)
	}
}

func TestJoinSeparatorIsPreserved(t *testing.T) {
	r := baseRelease()
	r.BasicInformation.Artists = []artist{
		{Name: "Khruangbin", Join: " & "},
		{Name: "Leon Bridges (2)", Join: ""},
	}

	if got := newRecord(r).Artist; got != "Khruangbin & Leon Bridges" {
		t.Errorf("Artist = %q, want %q", got, "Khruangbin & Leon Bridges")
	}
}

func TestAllMetadataIsTrimmed(t *testing.T) {
	rec := newRecord(baseRelease())

	checks := map[string]struct{ got, want string }{
		"Title":       {rec.Title, "Beauty's Pride"},
		"Format":      {rec.Format, "2×Vinyl, LP"},
		"Label":       {rec.Label, "Tamla"},
		"Catno":       {rec.Catno, "T 54086"},
		"CoverURL":    {rec.CoverURL, "https://i.discogs.com/1001.jpeg"},
		"ResourceURL": {rec.ResourceURL, "https://api.discogs.com/releases/1001"},
	}

	for name, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %q, want %q", name, c.got, c.want)
		}
		if c.got != strings.TrimSpace(c.got) {
			t.Errorf("%s = %q still has surrounding whitespace", name, c.got)
		}
	}

	wantGenres := []string{"Rock"}
	if len(rec.Genres) != 1 || rec.Genres[0] != wantGenres[0] {
		t.Errorf("Genres = %q, want %q", rec.Genres, wantGenres)
	}
	wantStyles := []string{"Pop Rock", "Funk"}
	if len(rec.Styles) != 2 || rec.Styles[0] != wantStyles[0] || rec.Styles[1] != wantStyles[1] {
		t.Errorf("Styles = %q, want %q", rec.Styles, wantStyles)
	}
}

func TestTitlesKeepTheirOwnParenthesisedSuffix(t *testing.T) {
	r := baseRelease()
	r.BasicInformation.Title = "Untitled Album (2)"
	r.BasicInformation.Artists = []artist{{Name: "Someone (4)"}}

	rec := newRecord(r)
	if rec.Title != "Untitled Album (2)" {
		t.Errorf("Title = %q, want %q", rec.Title, "Untitled Album (2)")
	}
	if rec.Artist != "Someone" {
		t.Errorf("Artist = %q, want %q", rec.Artist, "Someone")
	}
}

func TestTrimAllDropsBlankAndKeepsOrder(t *testing.T) {
	got := trimAll([]string{" Rock ", "", "  ", "Funk / Soul"})
	want := []string{"Rock", "Funk / Soul"}
	if len(got) != len(want) {
		t.Fatalf("trimAll = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("trimAll[%d] = %q, want %q", i, got[i], want[i])
		}
	}
	if trimAll(nil) != nil {
		t.Errorf("trimAll(nil) should stay nil")
	}
}
