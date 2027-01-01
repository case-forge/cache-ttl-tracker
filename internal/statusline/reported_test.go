package statusline

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/case-forge/cache-ttl-tracker/internal/state"
)

func ago(d time.Duration) time.Time { return time.Now().UTC().Add(-d) }

// show renders one line: the hooks' last touch (nil: no state file) against a prompt_cache object.
func show(t *testing.T, touch *time.Time, answered bool, cache map[string]any, records ...string) string {
	t.Helper()
	home := t.TempDir()
	if touch != nil {
		dir := state.Dir(home)
		state.Write(dir, filepath.Join(dir, "s.json"), state.CacheState{LastMessageUTC: state.FormatTimestamp(*touch), Answered: answered})
	}
	in := map[string]any{"session_id": "s", "model": map[string]any{"id": "claude-opus-5-6"}, "prompt_cache": cache}
	if len(records) > 0 {
		in["transcript_path"] = writeLines(t, home, "t.jsonl", records...)
	}
	data, _ := json.Marshal(in)
	var out bytes.Buffer
	Run(bytes.NewReader(data), &out, home)
	return plain(out.String())
}

func expiring(ttl string, touch time.Time) map[string]any {
	life := time.Hour
	if ttl == "5m" {
		life = 5 * time.Minute
	}
	return map[string]any{"ttl": ttl, "expires_at": touch.Add(life).Unix()}
}

func has(t *testing.T, line, want string) {
	t.Helper()
	if !strings.Contains(line, want) {
		t.Errorf("%q does not contain %q", line, want)
	}
}

func TestAnAnsweredTurnGoesByTheReportedExpiry(t *testing.T) {
	hooks, real := ago(2*time.Minute), ago(6*time.Minute) // a four-minute answer: the cache was used at its start
	has(t, show(t, &hooks, true, expiring("5m", real)), "cache: cold 06:0")
}

func TestARequestUnderWayKeepsTheNewerTouch(t *testing.T) {
	hooks, real := ago(1*time.Minute), ago(6*time.Minute)
	has(t, show(t, &hooks, false, expiring("5m", real)), "cache: warm 01:0")
}

func TestALaterReportWinsMidTurn(t *testing.T) {
	hooks, real := ago(20*time.Minute), ago(3*time.Minute)
	has(t, show(t, &hooks, false, expiring("1h", real)), "cache: warm 03:0")
}

func TestTheReportWorksBeforeAnyHookHasRun(t *testing.T) {
	has(t, show(t, nil, false, expiring("1h", ago(10*time.Minute))), "cache: warm 10:0")
	has(t, show(t, nil, false, map[string]any{"ttl": "1h"}), "no messages yet")
}

func TestANullOrImpossibleExpiryFallsBackToTheHooks(t *testing.T) {
	hooks := ago(10 * time.Minute)
	has(t, show(t, &hooks, true, map[string]any{"ttl": "1h", "expires_at": nil}), "cache: warm 10:0")
	has(t, show(t, &hooks, true, expiring("1h", time.Now().Add(time.Hour))), "cache: warm 10:0")
	has(t, show(t, &hooks, true, map[string]any{"ttl": "2h", "expires_at": time.Now().Unix()}), "cache: warm 10:0")
}

func rewriteAt(at time.Time) string {
	return turnRecord("claude-opus-5-6", 300_000, 0, 0, at.Format(time.RFC3339Nano), false)
}

func TestARewriteNamesItsCause(t *testing.T) {
	at := ago(time.Minute)
	cache := expiring("1h", at)
	cache["last_miss_at"] = at.Unix()
	for cause, want := range map[string]string{"tools_changed": "(tools changed)", "ttl_expired_1h": "(expired)", "something_new": "(something new)"} {
		cache["last_miss_cause"] = map[string]any{"causes": []string{cause}}
		has(t, show(t, &at, true, cache, rewriteAt(at)), "$$ 300k "+want)
	}
	cache["last_miss_at"] = at.Add(-61 * time.Second).Unix()
	if line := show(t, &at, true, cache, rewriteAt(at)); strings.Contains(line, "(something") {
		t.Errorf("an older miss explains nothing about this rewrite: %q", line)
	}
}

func TestAColdCacheSaysWhatTheNextMessageRewrites(t *testing.T) {
	at := ago(2 * time.Hour)
	cache := expiring("1h", at)
	cache["recache_tokens_if_cold"] = 312_000
	line := show(t, &at, true, cache, rewriteAt(at))
	has(t, line, "next $$ 312k")
	if strings.Contains(line, "$$ 300k") {
		t.Errorf("the last turn's rewrite should give way: %q", line)
	}
	cache["recache_tokens_if_cold"] = 50_000
	if line := show(t, &at, true, cache); strings.Contains(line, "next") {
		t.Errorf("a small context is not worth a figure: %q", line)
	}
	warm := ago(time.Minute)
	cache = expiring("1h", warm)
	cache["recache_tokens_if_cold"] = 312_000
	if line := show(t, &warm, true, cache); strings.Contains(line, "next") {
		t.Errorf("a warm cache is not about to be re-written: %q", line)
	}
}

func TestTheCauseTakesTheColourOfTheFigure(t *testing.T) {
	now := time.Now()
	var p Payload
	if err := json.Unmarshal([]byte(fmt.Sprintf(`{"prompt_cache":{"last_miss_at":%d,"last_miss_cause":{"causes":["likely_server_side"]}}}`, now.Unix())), &p); err != nil {
		t.Fatal(err)
	}
	for tokens, colour := range map[int]string{120_000: Green, 300_000: Yellow, 600_000: Yellow, 639_000: Red, 1_240_000: Red} {
		total := float64(tokens)
		p.PromptCache.RecacheIfCold = &total
		if !strings.Contains(p.nextRewrite(), colour) {
			t.Errorf("%d tokens: what the next message costs is in another colour", tokens)
		}
		scan := ScanResult{TurnRewrite: tokens, RewriteAt: &now}
		if got, want := p.missNote(scan), " "+colour+"(server side)"+Reset; got != want {
			t.Errorf("%d tokens: got %q, want %q", tokens, got, want)
		}
		if !strings.Contains(RewriteSegment(scan), colour) {
			t.Errorf("%d tokens: the figure is in another colour", tokens)
		}
	}
}

func TestExtraUsageSaysWhichCacheIsWarm(t *testing.T) {
	t.Setenv("TZ", "Europe/London")
	for seconds, want := range map[int][2]string{
		60:   {Green, "cache: warm 01:00 / cold by "},
		200:  {Yellow, "cache: cooling 03:20 / cold by "},
		280:  {Red, "cache: expiring 04:40 / cold by "},
		301:  {Yellow, "cache: warm on plan / cold on extra usage 05:01 / cold by "},
		2400: {Yellow, "cache: warm on plan / cold on extra usage 40:00 / cold by "},
		3500: {Red, "cache: expiring 58:20 / cold by "},
		4320: {Red, "cache: cold 1h12m / since "},
	} {
		home := t.TempDir()
		if err := os.MkdirAll(state.Dir(home), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(state.OverageFlagPath(home), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		touch, _ := json.Marshal(state.CacheState{LastMessageUTC: ago(time.Duration(seconds) * time.Second).Format(time.RFC3339Nano)})
		if err := os.WriteFile(filepath.Join(state.Dir(home), "s.json"), touch, 0o644); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		Run(strings.NewReader(`{"session_id":"s"}`), &out, home)
		if line := out.String(); !strings.Contains(plain(line), want[1]) || !strings.HasPrefix(line, want[0]) {
			t.Errorf("%ds: got %q, want %q", seconds, line, want)
		}
	}
}
