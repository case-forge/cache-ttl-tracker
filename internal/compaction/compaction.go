// Package compaction finds the last compaction that the context size set off,
// for the Stop hook to record and the status line to read.
package compaction

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	// A real compaction is followed by hundreds of kilobytes of re-attached
	// material, far past the status line's own read, so the hook looks
	// further back. Once a turn, and bounded whatever the transcript's size.
	tailBytes = 8 << 20
	// A compaction recorded as "auto" is also what idle compaction writes, at
	// whatever size the conversation had reached, after about 54 idle minutes.
	// Only one that follows a response this closely was set off by size.
	maxGap = 10 * time.Minute
)

// Event is an automatic compaction set off by the context size.
type Event struct {
	Tokens int       `json:"tokens"` // context size when it fired
	At     time.Time `json:"at"`
	Model  string    `json:"model"` // of the last response before it
}

type record struct {
	Type      string `json:"type"`
	Subtype   string `json:"subtype"`
	Sidechain bool   `json:"isSidechain"`
	Timestamp string `json:"timestamp"`
	Meta      struct {
		Trigger   string `json:"trigger"`
		PreTokens int    `json:"preTokens"`
	} `json:"compactMetadata"`
	Message struct {
		Model string          `json:"model"`
		Usage json.RawMessage `json:"usage"`
	} `json:"message"`
}

// Find returns the newest automatic compaction within reach, if it was set
// off by size. Only counts, times and the model name are decoded.
func Find(transcriptPath string) (Event, bool) {
	f, err := os.Open(transcriptPath)
	if err != nil {
		return Event{}, false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		return Event{}, false
	}
	if _, err := f.Seek(max(0, info.Size()-tailBytes), io.SeekStart); err != nil {
		return Event{}, false
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return Event{}, false
	}
	var found *Event
	rest := string(data)
	for rest != "" {
		cut := strings.LastIndexByte(rest, '\n')
		line := rest[cut+1:]
		rest = rest[:max(cut, 0)]
		wanted := `"compact_boundary"`
		if found != nil {
			wanted = `"usage"`
		}
		if !strings.Contains(line, wanted) {
			continue
		}
		var r record
		if json.Unmarshal([]byte(line), &r) != nil || r.Sidechain {
			continue
		}
		at, err := time.Parse(time.RFC3339Nano, r.Timestamp)
		if err != nil {
			continue
		}
		if found == nil {
			if r.Subtype != "compact_boundary" {
				continue
			}
			if r.Meta.Trigger != "auto" || r.Meta.PreTokens <= 0 {
				return Event{}, false
			}
			found = &Event{Tokens: r.Meta.PreTokens, At: at}
			continue
		}
		if r.Type != "assistant" || len(r.Message.Usage) == 0 || r.Message.Model == "<synthetic>" {
			continue
		}
		if found.At.Sub(at) > maxGap {
			return Event{}, false
		}
		found.Model = r.Message.Model
		return *found, true
	}
	return Event{}, false
}

func path(stateDir, sessionID string) string {
	return filepath.Join(stateDir, sessionID+".compaction.json")
}

// Record saves what Find sees for a session. Best-effort, as every hook is.
func Record(stateDir, sessionID, transcriptPath string) {
	e, ok := Find(transcriptPath)
	if !ok {
		return
	}
	data, err := json.Marshal(e)
	if err != nil || os.MkdirAll(stateDir, 0o755) != nil {
		return
	}
	_ = os.WriteFile(path(stateDir, sessionID), data, 0o644)
}

// Load returns the session's recorded compaction, or nil.
func Load(stateDir, sessionID string) *Event {
	data, err := os.ReadFile(path(stateDir, sessionID))
	if err != nil {
		return nil
	}
	var e Event
	if json.Unmarshal(data, &e) != nil || e.Tokens <= 0 {
		return nil
	}
	return &e
}
