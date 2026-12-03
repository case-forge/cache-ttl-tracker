package compaction

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func line(v map[string]any) string {
	data, _ := json.Marshal(v)
	return string(data)
}

func response(at time.Time) string {
	return line(map[string]any{"type": "assistant", "timestamp": at.Format(time.RFC3339Nano),
		"message": map[string]any{"model": "claude-opus-5", "usage": map[string]any{"input_tokens": 1}}})
}

func boundary(trigger string, at time.Time) string {
	return line(map[string]any{"type": "system", "subtype": "compact_boundary", "timestamp": at.Format(time.RFC3339Nano),
		"compactMetadata": map[string]any{"trigger": trigger, "preTokens": 367621}})
}

func transcript(t *testing.T, lines ...string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "s.jsonl")
	if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestOnlyASizeTriggeredCompactionIsFound(t *testing.T) {
	now := time.Now().UTC()
	// A real compaction is followed by far more than the status line reads.
	bulk := line(map[string]any{"type": "attachment", "text": strings.Repeat("x", 1<<20)})
	cases := []struct {
		name    string
		trigger string
		gap     time.Duration
		want    bool
	}{
		{"straight after a response", "auto", time.Second, true},
		{"at the longest gap", "auto", 10 * time.Minute, true},
		{"past it", "auto", 10*time.Minute + time.Second, false},
		{"idle compaction", "auto", 55 * time.Minute, false},
		{"asked for by hand", "manual", time.Second, false},
	}
	for _, c := range cases {
		p := transcript(t, response(now.Add(-c.gap)), boundary(c.trigger, now), bulk, response(now.Add(time.Second)))
		got, ok := Find(p)
		if ok != c.want || ok && (got.Tokens != 367621 || got.Model != "claude-opus-5") {
			t.Errorf("%s: got %+v %v", c.name, got, ok)
		}
	}
}

func TestRecordAndLoad(t *testing.T) {
	dir, now := t.TempDir(), time.Now().UTC()
	Record(dir, "s", transcript(t, response(now)))
	if got := Load(dir, "s"); got != nil {
		t.Errorf("no compaction, got %+v", got)
	}
	Record(dir, "s", transcript(t, response(now), boundary("auto", now)))
	if got := Load(dir, "s"); got == nil || got.Tokens != 367621 {
		t.Errorf("got %+v", got)
	}
}
