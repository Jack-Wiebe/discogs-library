package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDotEnvParsesAssignments(t *testing.T) {
	for _, k := range []string{"DISCOGS_USER", "TRIMMED", "QUOTED", "CRLF_KEY"} {
		forgetEnv(t, k)
	}

	path := writeEnv(t, ""+
		"DISCOGS_USER=bob\n"+
		"TRIMMED = spaced-value \n"+
		"QUOTED=\"quoted value\"\n"+
		"CRLF_KEY=crlf-value\r\n")

	loadDotEnv(path)

	for _, tc := range []struct{ key, want string }{
		{"DISCOGS_USER", "bob"},
		{"TRIMMED", "spaced-value"},
		{"QUOTED", "quoted value"},
		{"CRLF_KEY", "crlf-value"},
	} {
		if got := os.Getenv(tc.key); got != tc.want {
			t.Errorf("%s = %q, want %q", tc.key, got, tc.want)
		}
	}
}

func TestLoadDotEnvSkipsCommentsAndBlanks(t *testing.T) {
	forgetEnv(t, "REAL_KEY")

	path := writeEnv(t, ""+
		"# DISCOGS_USER=commented-out\n"+
		"\n"+
		"   \n"+
		"NOT_AN_ASSIGNMENT\n"+
		"=no-key\n"+
		"REAL_KEY=present\n")

	loadDotEnv(path)

	if got := os.Getenv("DISCOGS_USER"); got != "" {
		t.Errorf("commented line was applied: DISCOGS_USER = %q", got)
	}
	if got := os.Getenv("REAL_KEY"); got != "present" {
		t.Errorf("REAL_KEY = %q, want %q", got, "present")
	}
}

func TestLoadDotEnvDoesNotOverrideExistingEnv(t *testing.T) {
	setEnv(t, "DISCOGS_USER", "from-shell")
	path := writeEnv(t, "DISCOGS_USER=from-file\n")

	loadDotEnv(path)

	if got := os.Getenv("DISCOGS_USER"); got != "from-shell" {
		t.Errorf("DISCOGS_USER = %q, want %q — the shell must beat the file", got, "from-shell")
	}
}

func TestLoadDotEnvMissingFileIsNotAnError(t *testing.T) {
	loadDotEnv(filepath.Join(t.TempDir(), "does-not-exist.env"))
}

// writeEnv drops body in a fresh temp dir and returns its path.
func writeEnv(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write .env: %v", err)
	}
	return path
}

// forgetEnv clears key for the duration of the test and restores it after,
// so these cases stay independent of the machine's environment.
func forgetEnv(t *testing.T, key string) {
	t.Helper()
	prev, had := os.LookupEnv(key)
	t.Cleanup(func() {
		if had {
			_ = os.Setenv(key, prev)
			return
		}
		_ = os.Unsetenv(key)
	})
	_ = os.Unsetenv(key)
}

// setEnv pins key to want for the duration of the test.
func setEnv(t *testing.T, key, want string) {
	t.Helper()
	forgetEnv(t, key)
	_ = os.Setenv(key, want)
}
