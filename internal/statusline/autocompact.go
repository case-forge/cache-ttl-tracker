package statusline

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"
)

// Autocompact window, as Claude Code 2.1.334 describes it: "Auto will now
// compact near 400k tokens instead of 1M." The window can be set per model
// with /autocompact (stored under modelSettings.<model>.autoCompactWindow),
// for every model with a top-level "autoCompactWindow", with
// CLAUDE_CODE_AUTO_COMPACT_WINDOW, or with --autocompact on the command line.
// The value "auto" means the window Claude Code tunes for the model.
//
// What can be established from outside Claude Code is partial, so this only
// reports what it can name:
//
//   - an explicit setting or environment variable: that number;
//   - "auto" or nothing, on a Claude Code at or past AutoCompactDefaultVersion:
//     AutoCompactDefaultTokens, the documented default. The rollout is staged,
//     so this can be wrong for a while; the source says "default" so the
//     reader can tell;
//   - anything else (an older Claude Code, nothing set): unknown, shown as
//     before against the model's whole window.
//
// The --autocompact flag never reaches a status line command, so a session
// started with it shows its default until the setting is also written.
const (
	AutoCompactDefaultVersion = "2.1.334"
	AutoCompactDefaultTokens  = 400_000
	// AutoCompactMinTokens is Claude Code's own floor for the setting.
	AutoCompactMinTokens = 100_000
	autoCompactEnv       = "CLAUDE_CODE_AUTO_COMPACT_WINDOW"
)

// AutoCompact is what could be established about the threshold.
type AutoCompact struct {
	Tokens int    // 0 when unknown
	Source string // "env", "settings", "default" or ""
	Fired  int    // size the last threshold compaction fired at; 0 if none seen
}

// parseWindow reads "400000", 400000 or "auto". ok is false for anything
// unusable, including values under Claude Code's own floor.
func parseWindow(raw json.RawMessage) (n int, auto bool, ok bool) {
	v := strings.Trim(strings.TrimSpace(string(raw)), `"`)
	if v == "" || v == "null" {
		return 0, false, false
	}
	if strings.EqualFold(v, "auto") {
		return 0, true, true
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < AutoCompactMinTokens {
		return 0, false, false
	}
	return n, false, true
}

// DetectAutoCompact answers "what token count does this session compact at".
// Best-effort: an unreadable or malformed settings file is skipped.
//
// Precedence follows Claude Code's: the environment variable, then settings
// layers from the highest (managed) down to the lowest (user); inside one
// layer, the model's own entry beats the layer's top-level value. Only the
// three keys wanted are decoded, so nothing else in a settings file, its env
// block's tokens above all, is ever held.
func DetectAutoCompact(version, modelID, home, cwd string) AutoCompact {
	if n, auto, ok := parseWindow(json.RawMessage(os.Getenv(autoCompactEnv))); ok && !auto {
		return AutoCompact{Tokens: n, Source: "env"}
	}
	files := settingsFiles(home, cwd)
	want := normalizeModelID(modelID)
	for i := len(files) - 1; i >= 0; i-- {
		data, err := os.ReadFile(files[i])
		if err != nil {
			continue
		}
		var s struct {
			Window        json.RawMessage `json:"autoCompactWindow"`
			ModelSettings map[string]struct {
				Window json.RawMessage `json:"autoCompactWindow"`
			} `json:"modelSettings"`
			Env struct {
				Window json.RawMessage `json:"CLAUDE_CODE_AUTO_COMPACT_WINDOW"`
			} `json:"env"`
		}
		if json.Unmarshal(data, &s) != nil {
			continue
		}
		// The exact key beats a dated or [1m] spelling of the same model.
		var exact, alias json.RawMessage
		for key, ms := range s.ModelSettings {
			if want == "" || len(ms.Window) == 0 || normalizeModelID(key) != want {
				continue
			}
			if strings.EqualFold(strings.TrimSpace(key), strings.TrimSpace(modelID)) {
				exact = ms.Window
			} else if alias == nil {
				alias = ms.Window
			}
		}
		for _, raw := range []json.RawMessage{exact, alias, s.Window, s.Env.Window} {
			if n, auto, ok := parseWindow(raw); ok {
				if auto {
					return autoCompactDefault(version)
				}
				return AutoCompact{Tokens: n, Source: "settings"}
			}
		}
	}
	return autoCompactDefault(version)
}

func autoCompactDefault(version string) AutoCompact {
	if versionAtLeast(version, AutoCompactDefaultVersion) {
		return AutoCompact{Tokens: AutoCompactDefaultTokens, Source: "default"}
	}
	return AutoCompact{}
}
