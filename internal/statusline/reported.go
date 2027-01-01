package statusline

import (
	"fmt"
	"strings"
	"time"
)

// This file reads what Claude Code itself measures about the cache: when it
// expires, why it was last missed, and what a rebuild would write. The hooks'
// own clock stays as the fallback for a Claude Code that reports none of it.

// MissCause is prompt_cache.last_miss_cause. Claude Code may add names, so an
// unknown one is shown in its own words rather than dropped.
type MissCause struct {
	Causes []string `json:"causes"`
}

// reportedTouch is when the cached prefix was last used, worked back from the
// expiry Claude Code reports. Nil without an expiry and a known TTL, and for
// one that puts the last use in the future, which cannot be true.
func (p Payload) reportedTouch(now time.Time) *time.Time {
	ttl := p.ttlSeconds()
	if ttl == nil || p.PromptCache.ExpiresAt == nil || *p.PromptCache.ExpiresAt <= 0 {
		return nil
	}
	touch := time.Unix(int64(*p.PromptCache.ExpiresAt), 0).UTC().Add(-time.Duration(*ttl) * time.Second)
	if touch.After(now.Add(5 * time.Second)) {
		return nil
	}
	return &touch
}

// settleTouch picks between the hooks' last touch and the reported one. Once
// the turn is answered the reported time is the measurement and wins, even
// when it is earlier. While a request is under way the report still describes
// the response before it, so the later of the two is right.
func settleTouch(hooks time.Time, reported *time.Time, answered bool) time.Time {
	if reported != nil && (answered || reported.After(hooks)) {
		return *reported
	}
	return hooks
}

// missWindow is how far apart the rewrite in the transcript and the miss
// Claude Code reports may be and still be the same request.
const missWindow = 60 * time.Second

var missWords = map[string]string{
	"ttl_expired_5m":     "expired",
	"ttl_expired_1h":     "expired",
	"likely_server_side": "server side",
}

func missWord(cause string) string {
	if w, ok := missWords[cause]; ok {
		return w
	}
	return strings.ReplaceAll(cause, "_", " ")
}

// missNote says why this turn's rewrite happened, when Claude Code identified
// the cause of a miss at the same moment: " (tools changed)". It takes the
// figure's colour, so the two read as one message.
func (p Payload) missNote(scan ScanResult) string {
	pc := p.PromptCache
	if scan.TurnRewrite <= 0 || scan.RewriteAt == nil || pc == nil || pc.LastMissAt == nil || pc.LastMissCause == nil || len(pc.LastMissCause.Causes) == 0 {
		return ""
	}
	if gap := time.Unix(int64(*pc.LastMissAt), 0).Sub(*scan.RewriteAt); gap > missWindow || gap < -missWindow {
		return ""
	}
	var words []string
	for _, cause := range pc.LastMissCause.Causes {
		if w := missWord(cause); w != "" && len(words) < 2 {
			words = append(words, w)
		}
	}
	if len(words) == 0 {
		return ""
	}
	return fmt.Sprintf(" %s(%s)%s", rewriteColour(RewriteTier(scan.TurnRewrite)), strings.Join(words, ", "), Reset)
}

// nextRewrite is what the next message re-writes now the cache is cold:
// "next $$ 312k". Empty when Claude Code gives no figure, or a small one.
func (p Payload) nextRewrite() string {
	if p.PromptCache == nil || p.PromptCache.RecacheIfCold == nil || *p.PromptCache.RecacheIfCold <= rewriteMinContext {
		return ""
	}
	tokens := int(*p.PromptCache.RecacheIfCold)
	tier := RewriteTier(tokens)
	return fmt.Sprintf("  %snext %s %s%s", rewriteColour(tier), strings.Repeat("$", tier), formatDecimalMillions(tokens), Reset)
}
