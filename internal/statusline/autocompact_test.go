package statusline

import (
	"path/filepath"
	"strings"
	"testing"
)

func userSettings(t *testing.T, home, body string) {
	t.Helper()
	writeSettings(t, filepath.Join(home, ".claude", "settings.json"), body)
}

func TestAutoCompactDefaultsFromTheVersionOnly(t *testing.T) {
	t.Setenv(autoCompactEnv, "")
	home := t.TempDir()
	cases := []struct {
		version string
		want    int
		source  string
	}{
		{"2.1.333", 0, ""},
		{"2.1.334", 400_000, "default"},
		{"2.2.0", 400_000, "default"},
		{"", 0, ""},
	}
	for _, c := range cases {
		got := DetectAutoCompact(c.version, "claude-opus-5", home, "")
		if got.Tokens != c.want || got.Source != c.source {
			t.Errorf("version %q: got %+v, want %d %q", c.version, got, c.want, c.source)
		}
	}
}

func TestAutoCompactSettingsAndPrecedence(t *testing.T) {
	t.Setenv(autoCompactEnv, "")
	home := t.TempDir()
	userSettings(t, home, `{
	  "autoCompactWindow": 300000,
	  "modelSettings": {
	    "claude-sonnet-5-5": {"autoCompactWindow": 250000},
	    "claude-opus-5-5-20260101": {"autoCompactWindow": 600000}
	  }
	}`)
	cases := []struct {
		model string
		want  int
	}{
		{"claude-sonnet-5-5", 250_000},     // the model's own entry beats the top level
		{"claude-sonnet-5-5[1m]", 250_000}, // a [1m] spelling is the same model
		{"claude-opus-5-5", 600_000},       // a dated key matches the bare id
		{"claude-haiku-5-5", 300_000},      // no entry: the top-level value
	}
	for _, c := range cases {
		got := DetectAutoCompact("2.1.334", c.model, home, "")
		if got.Tokens != c.want || got.Source != "settings" {
			t.Errorf("%s: got %+v, want %d settings", c.model, got, c.want)
		}
	}
}

func TestAutoCompactEnvBeatsSettings(t *testing.T) {
	home := t.TempDir()
	userSettings(t, home, `{"autoCompactWindow": 300000}`)
	t.Setenv(autoCompactEnv, "500000")
	got := DetectAutoCompact("2.1.334", "claude-opus-5", home, "")
	if got.Tokens != 500_000 || got.Source != "env" {
		t.Errorf("got %+v", got)
	}
}

func TestAutoCompactAutoAndUnusableValuesFallBackToTheDefault(t *testing.T) {
	t.Setenv(autoCompactEnv, "")
	for _, body := range []string{
		`{"autoCompactWindow": "auto"}`,
		`{"autoCompactWindow": 99999}`, // under Claude Code's own floor
		`{"autoCompactWindow": "lots"}`,
		`{not json`,
	} {
		home := t.TempDir()
		userSettings(t, home, body)
		got := DetectAutoCompact("2.1.334", "claude-opus-5", home, "")
		if got.Tokens != 400_000 || got.Source != "default" {
			t.Errorf("%s: got %+v", body, got)
		}
		old := DetectAutoCompact("2.1.200", "claude-opus-5", home, "")
		if old.Tokens != 0 {
			t.Errorf("%s on an old version: got %+v, want unknown", body, old)
		}
	}
}

func TestAProjectSettingBeatsTheUserSetting(t *testing.T) {
	t.Setenv(autoCompactEnv, "")
	home, project := t.TempDir(), t.TempDir()
	userSettings(t, home, `{"autoCompactWindow": 300000}`)
	writeSettings(t, filepath.Join(project, ".claude", "settings.json"), `{"autoCompactWindow": 700000}`)
	if got := DetectAutoCompact("2.1.334", "claude-opus-5", home, project); got.Tokens != 700_000 {
		t.Errorf("got %+v", got)
	}
}

func TestTheGaugeIsAgainstTheThresholdWhenOneIsKnown(t *testing.T) {
	dir := t.TempDir()
	path := writeLines(t, dir, "session.jsonl", usageLine(nil)) // 222k in context
	payload := windowPayload(1_000_000)
	payload.TranscriptPath = path
	payload.Model = &ModelInfo{ID: "claude-opus-5"}
	scan := ScanTranscript(path, "")
	cases := []struct {
		ac   AutoCompact
		want string
	}{
		{AutoCompact{}, "context 222k/1M 22%"},
		{AutoCompact{Tokens: 400_000, Source: "default"}, "context 222k/368k 60%"},
		{AutoCompact{Tokens: 250_000, Source: "settings"}, "context 222k/218k 100%"},
		{AutoCompact{Tokens: 1_000_000, Source: "settings"}, "context 222k/968k 23%"}, // at the window: still fires short of it
		{AutoCompact{Tokens: 2_000_000, Source: "settings"}, "context 222k/1M 22%"},   // past it: no change
	}
	for _, c := range cases {
		got := strings.TrimSpace(plain(ContextSegmentFor(payload, scan, c.ac)))
		if got != c.want {
			t.Errorf("%+v: got %q, want %q", c.ac, got, c.want)
		}
	}
}
