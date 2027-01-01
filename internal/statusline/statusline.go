// Package statusline approximates prompt-cache freshness for the
// statusLine command, per session.
//
// No API exposes live prompt-cache state, so this estimates it from
// elapsed wall-clock time since the last assistant turn ended (written
// per-session by the tracker hook, "turn end" being the closest available
// proxy for "cache last touched") against the known TTLs:
//   - 1 hour, while on included subscription usage
//   - 5 minutes, once usage has fallen into paid overage credits
//
// Overage monitoring is off by default (most sessions stay on-plan and
// never hit overage); toggle it on by creating state.OverageFlagPath;
// remove it to go back to plan-only. The statusline re-reads the flag on
// every refresh, so toggling takes effect within one refresh interval, no
// restart needed.
//
//	Overage monitoring OFF (default): one estimate, assumes the 1h plan TTL.
//	  green (<1h elapsed): warm.  red (>=1h elapsed): cold.
//	Overage monitoring ON: both TTLs shown.
//	  green  (<5m elapsed):   warm under either TTL.
//	  amber  (5m-1h elapsed): warm on the 1h TTL, already cold if in overage.
//	  red    (>=1h elapsed):  cold under either TTL.
//
// Best-effort throughout; nothing here may panic or block the status line
// on error.
//
// The "cache: <label>" text is always bold. The trailing detail's weight
// toggles by fraction of the applicable TTL elapsed:
//
//	0-25%    bold    55-91.7% unbold
//	25-50%   unbold  91.7-100% bold
//	50-75%   bold    100%+    unbold
//
// For the default 1h TTL that's green 0-15m/15-30m, yellow 30-45m/45-55m,
// red 55-60m/60m+. Bold marks the fresher half of each colour's span.
// The 5m TTL has its own minute-by-minute scale (see bracketFiveMinute).
//
// Red-zone is a state report, not advice: three imperatives ("send message
// then compact", "compact now", "compact first") were removed over time
// after the owner's 2026-08-07 instruction to stop giving value judgements
// on whether/when to compact and just report the state of the cache. Bold
// red ("expiring") is the closing stretch *before* the TTL lapses:
// elapsed < ttl, the cache is still valid, the colour alone carries the
// urgency. Unbold red ("cold") means the TTL has genuinely lapsed; the
// trailing clock switches from "cold by HH:MM" to "since HH:MM" at that
// point, because an expiry that has already passed is a fact, not a
// forecast.
package statusline

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/case-forge/cache-ttl-tracker/internal/compaction"
	"github.com/case-forge/cache-ttl-tracker/internal/state"
)

// ANSI escapes. Colour is state; bold/dim is emphasis within that state.
const (
	Green  = "\033[32m"
	Yellow = "\033[33m"
	Red    = "\033[31m"
	Reset  = "\033[0m"
	Bold   = "\033[1m"
	Dim    = "\033[2m"
)

const (
	FiveMinSeconds = state.FiveMinSeconds
	OneHourSeconds = state.OneHourSeconds
)

// PostCompact is a ContextTokens sentinel: compaction has happened but no
// turn has run since, so no usage block yet describes the new window.
// Distinct from a nil pointer ("nothing readable at all") because the right
// thing to show differs; see ContextSegment.
const PostCompact = -1

// tailBytes bounds every transcript read. The statusline runs every second
// (refreshInterval: 1) and transcripts reach tens of MB, so this must never
// scan a whole file: 256 KiB comfortably spans the last few messages; if
// no usage block is found in it, the counter simply hides rather than
// escalating to a full read.
const tailBytes = 256 * 1024

// The three usage keys that make up what the model was *sent*.
// output_tokens is deliberately excluded: it is what came back, and it is
// already counted in the next turn's input.
func inputKeysSum(usage map[string]any) int {
	return asInt(usage["input_tokens"]) + asInt(usage["cache_creation_input_tokens"]) + asInt(usage["cache_read_input_tokens"])
}

// Payload is the statusLine command's stdin JSON.
type Payload struct {
	SessionID      string     `json:"session_id"`
	TranscriptPath string     `json:"transcript_path"`
	Model          *ModelInfo `json:"model"`
	Version        string     `json:"version"`
	Cwd            string     `json:"cwd"`
	Workspace      *struct {
		CurrentDir string `json:"current_dir"`
	} `json:"workspace"`
	ContextWindow *struct {
		Size int `json:"context_window_size"`
	} `json:"context_window"`
	PromptCache *PromptCache `json:"prompt_cache"`
}

// PromptCache is the part of the payload's prompt_cache object this tool
// reads (Claude Code 2.1.251 and later). Claude Code computes it from the
// cache token counts in the API's own responses, so its figures are
// measurements. See reported.go for the expiry, the miss and the rebuild.
type PromptCache struct {
	TTL           string     `json:"ttl"`        // "5m" or "1h"
	ExpiresAt     *float64   `json:"expires_at"` // epoch seconds; null when the last response reported no cache tokens
	LastMissAt    *float64   `json:"last_miss_at"`
	LastMissCause *MissCause `json:"last_miss_cause"` // 2.1.260 and later
	RecacheIfCold *float64   `json:"recache_tokens_if_cold"`
}

// ttlSeconds is the TTL Claude Code reports for the current cached prefix,
// or nil when the payload does not carry one (older Claude Code, no response
// yet, a provider that reports no cache tokens) or carries a value this tool
// does not know.
func (p Payload) ttlSeconds() *int {
	if p.PromptCache == nil {
		return nil
	}
	var v int
	switch p.PromptCache.TTL {
	case "5m":
		v = FiveMinSeconds
	case "1h":
		v = OneHourSeconds
	default:
		return nil
	}
	return &v
}

func (p Payload) workDir() string {
	if p.Workspace != nil && p.Workspace.CurrentDir != "" {
		return p.Workspace.CurrentDir
	}
	return p.Cwd
}

type ModelInfo struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
}

func (p Payload) modelID() string {
	if p.Model == nil {
		return ""
	}
	return p.Model.ID
}

// ScanResult is every transcript-derived fact the status line needs, from
// ONE pass over the tail. This used to be four separate re-reads/re-parses
// of the same 256 KiB tail (one per segment); at refreshInterval 1 that was
// four reads a second forever, worse with every segment added. Callers must
// call ScanTranscript once per refresh and pass the result down.
//
// Subagent turns are skipped throughout (isSidechain): a Task-tool subagent
// runs in its own context and writes its own usage blocks into this same
// transcript. Its window is not this session's window and its cache is not
// this thread's cache, so a small subagent must not read as "plenty of
// room" moments before the main context fills.
type ScanResult struct {
	ContextTokens    *int        // newest window size, any model; PostCompact or nil
	NewestModel      string      // model on the newest usage block, whichever model that is
	LastTouch        *time.Time  // when CurrentModel last had a turn here
	ReadTokens       int         // cache_read_input_tokens on CurrentModel's last turn
	TurnRewrite      int         // largest single request this turn that re-wrote most of its context
	RewriteAt        *time.Time  // when that request was answered
	CompactedAt      *time.Time  // newest compaction summary, when it carries a timestamp
	BeforeCompaction int         // the last real window size kept before it; 0 when none was
	Version          string      // Claude Code version stamped on the newest record
	Limit            *LimitPause // usage-limit refusals newer than any served response
}

func readTail(transcriptPath string) (string, bool) {
	if transcriptPath == "" {
		return "", false
	}
	f, err := os.Open(transcriptPath)
	if err != nil {
		return "", false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		return "", false
	}
	size := info.Size()
	start := int64(0)
	if size > tailBytes {
		start = size - tailBytes
	}
	if _, err := f.Seek(start, io.SeekStart); err != nil {
		return "", false
	}
	buf, err := io.ReadAll(f)
	if err != nil {
		return "", false
	}
	return strings.ToValidUTF8(string(buf), "�"), true
}

// splitLines mirrors Python's str.splitlines(): no trailing empty element
// for a file ending in "\n", CRLF tolerated.
func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, "\n")
	if parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	for i, p := range parts {
		parts[i] = strings.TrimSuffix(p, "\r")
	}
	return parts
}

var modelDateSuffix = regexp.MustCompile(`-\d{8}$`)

// normalizeModelID reduces a model id to the part both the statusline
// payload and the transcript agree on, for comparison only, never for
// display (ModelSegment shows the full display_name because "warm" is only
// meaningful alongside *which* model it is warm for).
//
// The payload carries the id the user *selected*, which can be decorated: a
// context variant (claude-opus-5[1m]), a pinned date
// (claude-opus-5-20260101), or a provider prefix
// (us.anthropic.claude-opus-5). message.model in the transcript is the bare
// id the API answered with. Comparing the two literally fails for every
// record, which silently reports a permanent model switch: observed live
// with a 1M-context variant, where every usage block got skipped and the
// line read "new model / full write next turn" on every turn of a session
// actually serving hundreds of thousands of cached-read tokens.
func normalizeModelID(id string) string {
	text := strings.TrimSpace(strings.ToLower(id))
	if i := strings.Index(text, "["); i >= 0 {
		text = text[:i]
	}
	if i := strings.LastIndex(text, "."); i >= 0 {
		text = text[i+1:]
	}
	text = modelDateSuffix.ReplaceAllString(text, "")
	return strings.TrimSpace(text)
}

func asInt(v any) int {
	switch t := v.(type) {
	case float64:
		return int(t)
	case json.Number:
		n, _ := t.Int64()
		return int(n)
	case int:
		return t
	default:
		return 0
	}
}

func asBool(v any) bool {
	b, _ := v.(bool)
	return b
}

// ScanTranscript is the single pass described on ScanResult.
func ScanTranscript(transcriptPath, currentModel string) ScanResult {
	var facts ScanResult
	tail, ok := readTail(transcriptPath)
	if !ok {
		return facts
	}

	wanted := normalizeModelID(currentModel)
	// Whether the usage blocks being read still belong to the turn in
	// progress. Flips false at the first prompt older than this turn,
	// which is what stops TurnRewrite reaching back into earlier turns.
	withinTurn := true
	// Whether a served response newer than the record in hand has been seen.
	// Refusals older than one are history, not a pause.
	served := false

	lines := splitLines(tail)
	for i := len(lines) - 1; i >= 0; i-- {
		line := lines[i]
		if !strings.Contains(line, `"usage"`) &&
			!strings.Contains(line, "isCompactSummary") &&
			!strings.Contains(line, `"promptId"`) {
			continue
		}
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			continue
		}
		if asBool(record["isSidechain"]) {
			continue
		}
		if facts.Version == "" {
			facts.Version, _ = record["version"].(string)
		}

		// A compaction newer than the newest usage block means the last
		// reading describes a window that no longer exists. The scan
		// continues past it: the cache facts predate the compaction and
		// are still true of the cache, which compaction does not
		// invalidate.
		if asBool(record["isCompactSummary"]) {
			if facts.ContextTokens == nil {
				v := PostCompact
				facts.ContextTokens = &v
			}
			if facts.CompactedAt == nil {
				stamp, _ := record["timestamp"].(string)
				if ts, err := time.Parse(time.RFC3339Nano, stamp); err == nil {
					facts.CompactedAt = &ts
				}
			}
			continue
		}

		// Checked *after* isCompactSummary: a compact summary is itself a
		// "user" record. Every tool result is a "user" record too, so the
		// turn boundary is one WITHOUT toolUseResult: an actual prompt.
		if t, _ := record["type"].(string); t == "user" {
			if _, hasToolResult := record["toolUseResult"]; !hasToolResult {
				withinTurn = false
			}
			continue
		}

		message, _ := record["message"].(map[string]any)
		if message == nil {
			continue
		}
		usage, _ := message["usage"].(map[string]any)
		if len(usage) == 0 {
			continue
		}

		model, _ := message["model"].(string)
		if refusal, ok := limitRefusal(record); ok {
			if !served {
				if facts.Limit == nil {
					facts.Limit = &refusal
				}
				facts.Limit.FirstRefusedAt = refusal.RefusedAt
			}
			continue
		}
		// Any other placeholder Claude Code writes for a failed request: no
		// model answered, so it says nothing about the window or the cache.
		if model == syntheticModel {
			continue
		}
		if !served {
			served = true
			if facts.Limit != nil {
				stamp, _ := record["timestamp"].(string)
				if ts, err := time.Parse(time.RFC3339Nano, stamp); err == nil {
					facts.Limit.ServedBefore = &ts
				}
			}
		}

		total := inputKeysSum(usage)
		if facts.NewestModel == "" {
			facts.NewestModel = model
		}
		if facts.ContextTokens == nil && total != 0 {
			v := total
			facts.ContextTokens = &v
		}

		// The largest rewrite among this turn's requests, across models,
		// because the question is what the turn cost rather than which
		// model spent it. Kept for the whole turn, not just the newest
		// request: a rewrite is almost always the first request of a turn,
		// and the cheap steps after it would otherwise erase it in seconds.
		if withinTurn {
			read := asInt(usage["cache_read_input_tokens"])
			if total > rewriteMinContext && read*10 < total {
				if uncached := total - read; uncached > facts.TurnRewrite {
					facts.TurnRewrite = uncached
					facts.RewriteAt = nil
					stamp, _ := record["timestamp"].(string)
					if ts, err := time.Parse(time.RFC3339Nano, stamp); err == nil {
						facts.RewriteAt = &ts
					}
				}
			}
		}

		if wanted != "" && normalizeModelID(model) != wanted {
			continue
		}

		if facts.LastTouch == nil {
			stamp, _ := record["timestamp"].(string)
			if ts, err := time.Parse(time.RFC3339Nano, stamp); err == nil {
				facts.LastTouch = &ts
			}
			facts.ReadTokens = asInt(usage["cache_read_input_tokens"])
		}

		// `!withinTurn` joins the condition deliberately: the other three
		// facts come from the newest matching block and are settled
		// almost immediately, so breaking on them alone would stop the
		// scan a step or two into the turn and TurnRewrite would miss
		// a rewrite further back in it.
		if facts.ContextTokens != nil && facts.LastTouch != nil && !withinTurn {
			break
		}
	}

	return facts
}

// ContextTokens is a single-fact adapter over ScanTranscript, for tests and
// any caller wanting one fact. Rendering must call ScanTranscript ONCE and
// pass the result down; reaching for this from Run is how the
// four-reads-a-second problem comes back.
func ContextTokens(transcriptPath string) *int {
	return ScanTranscript(transcriptPath, "").ContextTokens
}

// displayTZ is the zone the clock is shown in: the machine's own, which Go
// takes from the TZ environment variable or the operating system. The
// freshness arithmetic is in UTC regardless; this only affects what is
// printed. There is no setting for it: run with TZ set to show another zone.
func displayTZ() *time.Location { return time.Local }

// ContextLimit is the window the percentage is against: the size Claude Code
// reports for the session, otherwise 0 (unknown). It is deliberately not inferred from the model id: Claude Code
// knows the window it actually opened (a 1M variant, a gateway's own limit),
// and a table of model names goes stale with every release.
func ContextLimit(payload Payload) int {
	if payload.ContextWindow != nil && payload.ContextWindow.Size > 0 {
		return payload.ContextWindow.Size
	}
	return 0
}

// Bracket returns (colour, bold) for elapsed time as a fraction of
// ttlSeconds.
func Bracket(elapsed, ttlSeconds float64) (string, bool) {
	if ttlSeconds == FiveMinSeconds {
		return bracketFiveMinute(elapsed)
	}
	frac := 1.0
	if ttlSeconds != 0 {
		frac = elapsed / ttlSeconds
	}
	switch {
	case frac < 0.25:
		return Green, true
	case frac < 0.50:
		return Green, false
	case frac < 0.75:
		return Yellow, true
	case frac < 55.0/60.0:
		return Yellow, false
	case frac < 1.0:
		return Red, true
	default:
		return Red, false
	}
}

// bracketFiveMinute is the 5m TTL's own scale, one band per minute. The
// fractional scale above gives a 5m cache only 25s of red before expiry,
// which is too little warning to act on, so the 5m TTL cools after 2m and is
// expiring for its whole last minute:
//
//	0-1m bold green    2-3m bold yellow    4-5m bold red (expiring)
//	1-2m green         3-4m yellow         5m+  unbold red (cold)
func bracketFiveMinute(elapsed float64) (string, bool) {
	switch {
	case elapsed < 60:
		return Green, true
	case elapsed < 120:
		return Green, false
	case elapsed < 180:
		return Yellow, true
	case elapsed < 240:
		return Yellow, false
	case elapsed < FiveMinSeconds:
		return Red, true
	default:
		return Red, false
	}
}

// Label is the heading text: the state of the cache, and nothing else. No
// advice, by design; see the package doc.
//
// coldKnown is false only where the reading cannot settle the question:
// with overage monitoring on and the gap past 5m but inside the hour, the
// cache is cold if billing has tipped into overage and warm if it has not,
// so no state word is asserted in that case.
func Label(colour string, bold bool, coldKnown bool) string {
	switch colour {
	case Green:
		return "warm"
	case Yellow:
		return "cooling"
	}
	if bold {
		// The closing stretch before the TTL lapses: elapsed < ttl, so the
		// cache is still valid: "expiring" is what is true, not "cold".
		return "expiring"
	}
	if coldKnown {
		return "cold"
	}
	return ""
}

// StateWord is state only, no advice: what a suppressed label still
// shows (just compacted, or the post-red-reminder latch): the clock and
// colour already report the truth, so blanking the label too would leave a
// bare "cache:" reading as "nothing to report" rather than "cold, and
// deliberately not telling you what to do about it".
//
// Red-bold is not actually expired (elapsed < ttl), so it is still "warm"
// once the urgency cue is suppressed: only unbold red has genuinely
// lapsed.
func StateWord(colour string, bold bool) string {
	switch colour {
	case Green:
		return "warm"
	case Yellow:
		return "cooling"
	}
	if bold {
		return "warm"
	}
	return "cold"
}

func formatDecimalMillions(n int) string {
	if n >= 1_000_000 {
		return fmt.Sprintf("%.2fM", float64(n)/1_000_000)
	}
	return fmt.Sprintf("%dk", n/1000)
}

func formatWholeMillions(n int) string {
	if n >= 1_000_000 {
		return fmt.Sprintf("%dM", n/1_000_000)
	}
	return fmt.Sprintf("%dk", n/1000)
}

func ContextSegment(payload Payload, scan ScanResult) string {
	return ContextSegmentFor(payload, scan, AutoCompact{})
}

// ContextSegmentFor is ContextSegment with the autocompact threshold, when one
// could be established (see DetectAutoCompact). The gauge is then against the
// size the session compacts at, not the model's whole window: 312k of a 1M
// window is 31% and green, but 78% of the way to a compaction at 400k.
// Compaction fires short of the threshold, so that point is the full gauge
// (see Full). A threshold past the window changes nothing.
func ContextSegmentFor(payload Payload, scan ScanResult, ac AutoCompact) string {
	if scan.ContextTokens == nil {
		return ""
	}
	tokens := *scan.ContextTokens
	if tokens == PostCompact {
		// Just compacted: no response has measured the new window yet. Show
		// the size it had reached, if it was kept, in the same form as every
		// other line; the "compacted" heading says it is the old figure. The
		// gauge shows the new window with the next response.
		if scan.BeforeCompaction <= 0 {
			return ""
		}
		tokens = scan.BeforeCompaction
	}
	limit := ContextLimit(payload)
	if limit == 0 {
		// No window reported (an older Claude Code): the count is still true,
		// a percentage would be a guess.
		return fmt.Sprintf("  %scontext %s%s", Dim, formatDecimalMillions(tokens), Reset)
	}
	limit = ac.Full(limit)
	pct := int(math.Round(100 * float64(tokens) / float64(limit)))
	if pct > 100 {
		pct = 100
	}
	// Green while there is room, amber from 60%, red from 80%, the same
	// direction as the cache clock beside it, where green is "warm" and
	// red is the urgent state. Both go green -> red as the moment to act
	// approaches.
	var colour string
	switch {
	case pct < 60:
		colour = Green
	case pct < 80:
		colour = Yellow
	default:
		colour = Red
	}
	shown := formatDecimalMillions(tokens)
	ceiling := formatWholeMillions(limit)
	return fmt.Sprintf("  %scontext %s/%s %d%%%s", colour, shown, ceiling, pct, Reset)
}

// A request "rewrites" the cache when it read under a tenth of its context
// from cache and the context is over rewriteMinContext. That is a cold start,
// a compaction, a model switch or a cache that went cold: every case where
// most of the window was billed as a cache write instead of read at a tenth
// of the price. A small context is excluded because its share of cache reads
// is always low and the cost is too small to mention.
const rewriteMinContext = 50_000

// rewriteTierTokens is one "$": a rewrite is shown with one dollar sign per
// 200K tokens re-written, rounded up, to a maximum of five.
const (
	rewriteTierTokens = 200_000
	rewriteMaxTier    = 5
)

// RewriteTier is the number of dollar signs for a rewrite of this many
// tokens: 1 up to 200K, 2 up to 400K, and so on to 5.
func RewriteTier(tokens int) int {
	tier := (tokens + rewriteTierTokens - 1) / rewriteTierTokens
	if tier < 1 {
		return 1
	}
	if tier > rewriteMaxTier {
		return rewriteMaxTier
	}
	return tier
}

// rewriteColour is the colour of a rewrite's size: green for one sign, yellow
// for two or three, red for four or five.
func rewriteColour(tier int) string {
	switch {
	case tier >= 4:
		return Red
	case tier >= 2:
		return Yellow
	}
	return Green
}

// RewriteSegment reports, for the turn in progress, the largest request that
// re-wrote most of its context, as dollar signs sized by tokens and the
// token count: "$$$ 412k". Green for one, yellow for two or three, red for
// four or five. The signs carry the size on their own, so the colour is
// never the only signal.
//
// This replaced an opt-in "turn: Nk full price" segment that summed every
// uncached token in the turn. Most of that was ordinary new content, so it
// fired on a third of turns; the rewrite is the expensive event, and it is
// rare. It is shown unconditionally and has no setting.
func RewriteSegment(scan ScanResult) string {
	if scan.TurnRewrite <= 0 {
		return ""
	}
	tier := RewriteTier(scan.TurnRewrite)
	return fmt.Sprintf("  %s%s %s%s", rewriteColour(tier), strings.Repeat("$", tier), formatDecimalMillions(scan.TurnRewrite), Reset)
}

// ElapsedClock is the one clock both the cold and the compacted segments
// use. It renders MM:SS while under an hour, where the seconds earn their
// place, then from the largest unit that is not zero down to minutes:
// "5h05m", "1d0h00m", "1w1d8h05m", "2mo1w3d4h05m", "1y2mo3w4d5h06m". Plain
// MM:SS past an hour would keep counting into "300:00" and ask the reader to
// divide. "mo" is months, so "m" only ever means minutes. A month is 30 days
// and a year 365, which is close enough for a figure read as "about this
// long".
func ElapsedClock(elapsed float64) string {
	if elapsed < 0 {
		elapsed = 0
	}
	minutes := int(elapsed) / 60
	if minutes < 60 {
		return fmt.Sprintf("%02d:%02d", minutes, int(elapsed)%60)
	}
	days := minutes / 1440
	years := days / 365
	days %= 365
	months := days / 30
	days %= 30
	weeks := days / 7
	days %= 7

	var b strings.Builder
	started := false
	for _, u := range []struct {
		n    int
		unit string
	}{{years, "y"}, {months, "mo"}, {weeks, "w"}, {days, "d"}, {minutes / 60 % 24, "h"}} {
		if started || u.n > 0 {
			fmt.Fprintf(&b, "%d%s", u.n, u.unit)
			started = true
		}
	}
	fmt.Fprintf(&b, "%02dm", minutes%60)
	return b.String()
}

// ModelSwitched reports whether the model has changed to one with no cache
// in the visible window. Requires a newest block to compare against: an
// empty tail means "nothing known", which must keep the existing wall-clock
// behaviour rather than assert a switch. A block for the current model
// anywhere in the tail means that model *does* have a cache here, and
// since switching away does not destroy the old model's cache, switching
// back inside the TTL is genuinely cheap and must not read as cold.
func ModelSwitched(facts ScanResult, currentModel string) bool {
	if currentModel == "" || facts.NewestModel == "" {
		return false
	}
	if facts.LastTouch != nil {
		return false
	}
	// Ground truth beats inference. Everything above reasons about cache
	// identity from model *names*; this fact comes from the API's own
	// accounting. A turn that read cache_read_input_tokens > 0
	// demonstrably hit a warm cache, so "full write next turn" is false
	// regardless of what the ids look like.
	if facts.ReadTokens > 0 {
		return false
	}
	return normalizeModelID(facts.NewestModel) != normalizeModelID(currentModel)
}

// LabelSuppressedByCompaction is true from a compaction until the next
// response writes a real context figure. In that state the cache segment
// reports the time of the compaction instead of a clock.
func LabelSuppressedByCompaction(scan ScanResult) bool {
	return scan.ContextTokens != nil && *scan.ContextTokens == PostCompact
}

// ShortModel is the family and version without the vendor prefix:
// "opus-5", not "claude-opus-5". A trailing-dash slice would give the
// version alone, which names nothing: "5" is true of Opus 5, Sonnet 5 and
// Fable 5 alike, and telling those apart is the entire point.
func ShortModel(modelID string) string {
	if modelID == "" {
		return ""
	}
	if strings.HasPrefix(modelID, "claude-") {
		return modelID[len("claude-"):]
	}
	return modelID
}

// ModelSegment names which model this session is on, shown permanently
// rather than only on a switch turn. Since caches are per-model, "warm" is
// only meaningful alongside the model it is warm *for*, and a session
// resumed hours later gives no other on-screen clue which model is
// answering. Prefers model.display_name (already formatted by the harness)
// over slicing the id.
func ModelSegment(payload Payload) string {
	if payload.Model == nil {
		return ""
	}
	name := strings.TrimSpace(payload.Model.DisplayName)
	if name == "" {
		name = ShortModel(payload.Model.ID)
	}
	if name == "" {
		return ""
	}
	return fmt.Sprintf("%s%s%s  ", Dim, name, Reset)
}

func readPayload(r io.Reader) Payload {
	data, _ := io.ReadAll(r)
	var p Payload
	_ = json.Unmarshal(data, &p)
	return p
}

// Run renders one statusline refresh. home lets tests point STATE_DIR
// somewhere private instead of a real $HOME.
func Run(stdin io.Reader, stdout io.Writer, home string) {
	payload := readPayload(stdin)
	sessionID := state.SanitizeSessionID(payload.SessionID)
	currentModel := payload.modelID()

	// The single read. Everything transcript-derived below comes off this
	// one scan; nothing after this line may re-read the transcript.
	scan := ScanTranscript(payload.TranscriptPath, currentModel)
	// A real figure is kept for a compaction to show; a compaction reads it back.
	if scan.ContextTokens != nil {
		if *scan.ContextTokens > 0 {
			rememberContext(home, sessionID, *scan.ContextTokens)
		} else if *scan.ContextTokens == PostCompact {
			scan.BeforeCompaction = recallContext(home, sessionID)
		}
	}
	// The TTL is Claude Code's own report, a measurement taken by the
	// program that made the request. A payload without one (Claude Code
	// older than 2.1.251, or no response yet) shows the clock on the 1h
	// default and names no TTL.
	ttl := payload.ttlSeconds()

	// Resolved before the state-file read so the "no messages yet" line
	// carries them too: that is the one moment a fresh session has
	// nothing else on screen.
	model := ModelSegment(payload)
	acVersion := payload.Version
	if acVersion == "" {
		acVersion = scan.Version
	}
	ac := DetectAutoCompact(acVersion, currentModel, home, payload.workDir()).
		Observed(state.Dir(home), currentModel, ContextLimit(payload), compaction.Load(state.Dir(home), sessionID), time.Now())
	context := ContextSegmentFor(payload, scan, ac)
	trailer := RewriteSegment(scan) + payload.missNote(scan) + context

	stateDir := state.Dir(home)
	statePath := filepath.Join(stateDir, sessionID+".json")
	now := time.Now().UTC()
	cs, err := state.Read(statePath)
	var last time.Time
	if err == nil {
		last, err = cs.LastTouch()
	}
	// The hooks have recorded nothing (the plugin was installed mid-session)
	// but Claude Code knows when the cache was last used: go by that.
	reported := payload.reportedTouch(now)
	if err != nil && reported != nil {
		last, err = *reported, nil
	}
	if err != nil {
		fmt.Fprintf(stdout, "%s%s%scache: no messages yet%s%s\n", model, Yellow, Bold, Reset, trailer)
		return
	}

	// A usage-limit pause: the hooks recorded touches for requests that were
	// refused, so the clock goes back to the last response actually served.
	pause := scan.Limit.Active(last, now)
	if pause != nil {
		last = pause.LastServed(last)
	} else {
		last = settleTouch(last, reported, cs.Answered)
	}

	// A compaction the hooks did not see (the PreCompact hook has not been
	// confirmed to fire for idle compaction) still shows in the transcript.
	// It rewrites the window, so the clock restarts from it.
	if scan.CompactedAt != nil && scan.CompactedAt.After(last) {
		last = *scan.CompactedAt
	}

	elapsed := now.Sub(last).Seconds()
	elapsedClock := ElapsedClock(elapsed)
	tz := displayTZ()
	planExpiryLocal := last.Add(OneHourSeconds * time.Second).In(tz)
	postRedReminder := cs.PostRedReminder

	// A switch is reported before any clock arithmetic, because the clock
	// cannot describe it: elapsed time since the *old* model's cache was
	// touched says nothing about the new model, which has no cache for
	// this prefix at all. Bold is deliberately withheld: bold red means
	// the urgent closing stretch, and compacting a window with no warm
	// cache behind it saves nothing.
	if ModelSwitched(scan, currentModel) {
		fmt.Fprintf(stdout, "%s%s%scache: cold%s %snew model / full write next turn%s%s\n",
			model, Red, Bold, Reset, Red, Reset, trailer)
		return
	}

	// Until the next response the window is the freshly written summary,
	// small and cheap to rebuild, so there is no cache worth watching: the
	// clock would only count down a cache holding the conversation that was
	// just replaced. Say when it happened and show nothing to act on.
	if LabelSuppressedByCompaction(scan) {
		at := last
		if scan.CompactedAt != nil {
			at = *scan.CompactedAt
		}
		fmt.Fprintf(stdout, "%s%s%scache: compacted%s %s%s / since %s%s%s\n",
			model, Green, Bold, Reset,
			Green, ElapsedClock(now.Sub(at).Seconds()), at.In(tz).Format("15:04"), Reset, trailer)
		return
	}

	var colour string
	var detailBold bool
	var label, eta string

	// Idle compaction: when one is expected, the cache has 54 minutes to
	// live, not 60, and what ends it is a compaction rather than an expiry.
	// Only while elapsed is inside the 54 minutes; after that the plain
	// clock below takes over, so a compaction that never came (feature
	// removed, a different front end) degrades to the old behaviour.
	assumedTTL := OneHourSeconds
	if ttl != nil {
		assumedTTL = *ttl
	} else if state.OverageMonitorOn(home) {
		assumedTTL = FiveMinSeconds
	}
	idleVersion := payload.Version
	if idleVersion == "" {
		idleVersion = scan.Version
	}
	idle := DetectIdleCompaction(idleVersion, home, payload.workDir())
	idleArmed := idle.Armed(scan.ContextTokens, assumedTTL)
	// No compaction is expected during a usage-limit pause: its request would
	// be refused too. The plain clock tells the truth and the note says why.
	idleActive := idleArmed && pause == nil && elapsed < IdleCompactAfterSeconds

	if idleActive {
		colour, detailBold, label, eta = IdleCompactView(elapsed, last, tz, postRedReminder)
	} else if ttl != nil {
		measuredTTL := *ttl
		// Measured beats both the flag file and the ambiguity it forces:
		// with the real TTL there is no "warm on plan / cold on extra
		// usage" to hedge about.
		expiryLocal := last.Add(time.Duration(measuredTTL) * time.Second).In(tz)
		colour, detailBold = Bracket(elapsed, float64(measuredTTL))
		if postRedReminder {
			label = StateWord(colour, detailBold)
		} else {
			label = Label(colour, detailBold, true)
		}
		ttlName := "5m"
		if measuredTTL >= OneHourSeconds {
			ttlName = "1h"
		}
		lead := "cold by"
		if elapsed >= float64(measuredTTL) {
			lead = "since"
		}
		eta = fmt.Sprintf("%s %s (%s TTL)", lead, expiryLocal.Format("15:04"), ttlName)
	} else if state.OverageMonitorOn(home) {
		// Paid extra usage has a five-minute cache, the plan an hour's, and
		// Claude Code has not said which this is. Inside five minutes both
		// are warm and past the hour both are cold; between the two it
		// depends, so the line says so and is never greener than yellow.
		extraLapsed := elapsed >= FiveMinSeconds
		clock := FiveMinSeconds
		if extraLapsed {
			clock = OneHourSeconds
		}
		colour, detailBold = Bracket(elapsed, float64(clock))
		if extraLapsed && colour == Green {
			colour, detailBold = Yellow, false
		}
		switch {
		case extraLapsed && colour == Yellow:
			label = "warm on plan / cold on extra usage"
		case postRedReminder:
			label = StateWord(colour, detailBold)
		default:
			label = Label(colour, detailBold, true)
		}
		plan := planExpiryLocal.Format("15:04")
		switch {
		case elapsed >= OneHourSeconds:
			eta = "since " + plan
		case extraLapsed:
			eta = "cold by " + plan + " (plan)"
		default:
			eta = fmt.Sprintf("cold by %s (extra usage) or %s (plan)", last.Add(FiveMinSeconds*time.Second).In(tz).Format("15:04"), plan)
		}
	} else {
		colour, detailBold = Bracket(elapsed, OneHourSeconds)
		if postRedReminder {
			label = StateWord(colour, detailBold)
		} else {
			label = Label(colour, detailBold, true)
		}
		// No measured TTL, so no expiry time to forecast and no TTL to
		// name: the clock and colour stay on the 1h default. Once the hour
		// has passed the cache is cold on either TTL, so "since" is safe to
		// show (a past time, at worst a few minutes out after hours of
		// idling). Inside the hour any time would be a forecast on a
		// guess, so none is shown. The TTL and the forecast come back with
		// the next response that reports one.
		if elapsed >= OneHourSeconds {
			eta = "since " + planExpiryLocal.Format("15:04")
		}
	}

	// Cold: the last turn's rewrite is history. What matters now is what the
	// next message will re-write.
	if elapsed >= float64(assumedTTL) && label == "cold" {
		if next := payload.nextRewrite(); next != "" {
			trailer = next + context
		}
	}

	detailWeight := ""
	if detailBold {
		detailWeight = Bold
	}
	heading := "cache:"
	if label != "" {
		heading = "cache: " + label
	}
	if eta != "" {
		eta = " / " + eta
	}
	fmt.Fprintf(stdout, "%s%s%s%s%s %s%s%s%s%s%s\n",
		model, colour, Bold, heading, Reset,
		colour, detailWeight, elapsedClock, eta, Reset, trailer)
}
