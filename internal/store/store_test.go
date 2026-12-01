package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"discogs-library/internal/discogs"
)

func sampleSnapshot() *Snapshot {
	return &Snapshot{
		SyncedAt: time.Date(2026, time.November, 28, 9, 30, 0, 0, time.UTC),
		Records: []discogs.Record{
			{
				ReleaseID: 22078948,
				Artist:    "Big Thief",
				Artists:   []string{"Big Thief"},
				Title:     "Dragon New Warm Mountain I Believe In You",
				Year:      2022,
				Format:    "2×Vinyl, LP, Album",
				Label:     "4AD",
				Catno:     "4AD0408LP",
				Genres:    []string{"Rock", "Folk, World, & Country"},
				Styles:    []string{"Indie Rock"},
				DateAdded: time.Date(2026, time.November, 27, 22, 46, 12, 0, time.UTC),
				CoverURL:  "https://i.discogs.com/cover.jpg",
			},
			{
				ReleaseID: 1,
				Artist:    "Khruangbin & Leon Bridges",
				Artists:   []string{"Khruangbin", "Leon Bridges"},
				Title:     "Texas Sun",
				Year:      2020,
				DateAdded: time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC),
			},
		},
	}
}

func TestSaveThenLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "collection.json")
	s := New(path)
	want := sampleSnapshot()

	if err := s.Save(want); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := s.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !got.SyncedAt.Equal(want.SyncedAt) {
		t.Errorf("SyncedAt = %v, want %v", got.SyncedAt, want.SyncedAt)
	}
	if len(got.Records) != len(want.Records) {
		t.Fatalf("got %d records, want %d", len(got.Records), len(want.Records))
	}
	for i, w := range want.Records {
		g := got.Records[i]
		if g.ReleaseID != w.ReleaseID || g.Artist != w.Artist || g.Title != w.Title {
			t.Errorf("record %d = %+v, want %+v", i, g, w)
		}
		if !g.DateAdded.Equal(w.DateAdded) {
			t.Errorf("record %d DateAdded = %v, want %v", i, g.DateAdded, w.DateAdded)
		}
		if g.Format != w.Format || g.Label != w.Label || g.Catno != w.Catno {
			t.Errorf("record %d metadata mismatch: got %q/%q/%q", i, g.Format, g.Label, g.Catno)
		}
		if len(g.Genres) != len(w.Genres) {
			t.Errorf("record %d Genres = %v, want %v", i, g.Genres, w.Genres)
		}
	}
}

func TestLoadMissingFileReturnsNotExist(t *testing.T) {
	s := New(filepath.Join(t.TempDir(), "collection.json"))

	_, err := s.Load()
	if err == nil {
		t.Fatal("expected an error for a missing cache file")
	}
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("error = %v, want fs.ErrNotExist", err)
	}
}

func TestLoadCorruptFileReturnsError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "collection.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := New(path).Load(); err == nil {
		t.Fatal("expected an error for a corrupt cache file")
	}
}

func TestSaveLeavesNoTemporaryFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "collection.json")
	s := New(path)

	if err := s.Save(sampleSnapshot()); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := s.Save(sampleSnapshot()); err != nil {
		t.Fatalf("second Save: %v", err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "collection.json" {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("directory holds %v, want only [collection.json]", names)
	}
}

func TestSaveReplacesPreviousSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "collection.json")
	s := New(path)

	first := sampleSnapshot()
	if err := s.Save(first); err != nil {
		t.Fatalf("first Save: %v", err)
	}

	second := sampleSnapshot()
	second.SyncedAt = second.SyncedAt.Add(time.Hour)
	second.Records = second.Records[:1]
	if err := s.Save(second); err != nil {
		t.Fatalf("second Save: %v", err)
	}

	got, err := s.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !got.SyncedAt.Equal(second.SyncedAt) {
		t.Errorf("SyncedAt = %v, want %v", got.SyncedAt, second.SyncedAt)
	}
	if len(got.Records) != 1 {
		t.Errorf("got %d records, want 1", len(got.Records))
	}
}

func TestSaveCreatesParentDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "deeply", "nested")
	s := New(filepath.Join(dir, "collection.json"))

	if err := s.Save(sampleSnapshot()); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "collection.json")); err != nil {
		t.Errorf("cache file not created: %v", err)
	}
}

func TestLoadEmptyRecordsYieldsUsableSlice(t *testing.T) {
	path := filepath.Join(t.TempDir(), "collection.json")
	s := New(path)

	if err := s.Save(&Snapshot{SyncedAt: time.Now().UTC()}); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := s.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.Records == nil {
		t.Error("Records is nil; want an empty non-nil slice")
	}
	if len(got.Records) != 0 {
		t.Errorf("got %d records, want 0", len(got.Records))
	}
}
