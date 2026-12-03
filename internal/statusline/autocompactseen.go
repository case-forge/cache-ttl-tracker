package statusline

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/case-forge/cache-ttl-tracker/internal/compaction"
)

// Claude Code compacts before the autocompact window is reached: about 32k
// under it (367,621 tokens against 400k on 2.1.334). That is the full gauge,
// until a compaction the Stop hook found shows another figure.
const (
	AutoCompactHeadroomTokens = 32_000
	// An older record (a resumed session) may predate the settings now in
	// force. Long enough to cover a long turn: the hook records at its end.
	autoCompactFreshFor = 6 * time.Hour
	observedFile        = "autocompact-observed.json"
)

type observation struct {
	At     time.Time `json:"at"`
	Tokens int       `json:"tokens"`
}

// Observed adds what the last threshold compaction showed, first learning from
// the one the hook recorded for this session. It is kept per model, window and configured
// threshold, so changing the setting drops the old figure at once, while a
// default that moves under the same configuration is picked up after one
// compaction, by every session. Best-effort throughout.
func (ac AutoCompact) Observed(stateDir, model string, window int, seen *compaction.Event, now time.Time) AutoCompact {
	if ac.Tokens <= 0 || window <= 0 || ac.Tokens > window {
		return ac
	}
	key := fmt.Sprintf("%s|%d|%d", normalizeModelID(model), ac.Tokens, window)
	path := filepath.Join(stateDir, observedFile)
	all := map[string]observation{}
	if data, err := os.ReadFile(path); err == nil && json.Unmarshal(data, &all) != nil {
		all = map[string]observation{}
	}
	if all == nil {
		all = map[string]observation{}
	}
	learn := seen != nil && seen.Tokens >= AutoCompactMinTokens-AutoCompactHeadroomTokens && seen.Tokens <= window &&
		now.Sub(seen.At) < autoCompactFreshFor && normalizeModelID(seen.Model) == normalizeModelID(model)
	if learn {
		// Each compaction is learned once, under the configuration then in
		// force: after a setting changes, the same record must not return.
		for _, o := range all {
			learn = learn && seen.At.After(o.At)
		}
	}
	if learn {
		all[key] = observation{At: seen.At, Tokens: seen.Tokens}
		writeObserved(stateDir, path, all)
	}
	if o := all[key]; o.Tokens > 0 && o.Tokens <= window {
		ac.Fired = o.Tokens
	}
	return ac
}

// writeObserved replaces the file in one step: several sessions share it.
func writeObserved(dir, path string, all map[string]observation) {
	data, err := json.Marshal(all)
	if err != nil || os.MkdirAll(dir, 0o755) != nil {
		return
	}
	tmp := fmt.Sprintf("%s.%d", path, os.Getpid())
	if os.WriteFile(tmp, data, 0o644) != nil || os.Rename(tmp, path) != nil {
		_ = os.Remove(tmp)
	}
}

// Full is the token count the gauge treats as full, against a window of the
// given size. A threshold past the window, or none, leaves the whole window.
func (ac AutoCompact) Full(window int) int {
	switch {
	case ac.Tokens <= 0 || ac.Tokens > window:
		return window
	case ac.Fired > 0:
		return ac.Fired
	}
	return ac.Tokens - AutoCompactHeadroomTokens
}
