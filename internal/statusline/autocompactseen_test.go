package statusline

import (
	"testing"
	"time"

	"github.com/case-forge/cache-ttl-tracker/internal/compaction"
)

func TestTheLastCompactionSetsTheFullGauge(t *testing.T) {
	dir, now := t.TempDir(), time.Now().UTC()
	base := AutoCompact{Tokens: 400_000, Source: "default"}
	changed := AutoCompact{Tokens: 600_000, Source: "settings"}
	full := func(ac AutoCompact, seen *compaction.Event) int {
		return ac.Observed(dir, "claude-opus-5", 1_000_000, seen, now).Full(1_000_000)
	}
	seen := func(tokens int, age time.Duration, model string) *compaction.Event {
		return &compaction.Event{Tokens: tokens, At: now.Add(-age), Model: model}
	}
	if got := full(base, nil); got != 368_000 {
		t.Errorf("nothing seen: %d", got)
	}
	if got := full(base, seen(150_000, 6*time.Hour, "claude-opus-5")); got != 368_000 {
		t.Errorf("a stale record was learned from: %d", got)
	}
	if got := full(base, seen(150_000, time.Minute, "claude-haiku-5")); got != 368_000 {
		t.Errorf("another model's record was learned from: %d", got)
	}
	// A default that has moved shows after one compaction, and is kept.
	latest := seen(467_000, 2*time.Minute, "claude-opus-5")
	if got := full(base, latest); got != 467_000 {
		t.Errorf("seen: %d", got)
	}
	if got := full(base, nil); got != 467_000 {
		t.Errorf("not kept: %d", got)
	}
	if got := full(base, seen(300_000, 3*time.Minute, "claude-opus-5")); got != 467_000 {
		t.Errorf("an older record replaced a newer one: %d", got)
	}
	// A changed setting drops the figure, and the session's old record,
	// still on disk, does not bring it back.
	if got := full(changed, latest); got != 568_000 {
		t.Errorf("new setting: %d", got)
	}
}
