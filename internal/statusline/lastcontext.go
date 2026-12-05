package statusline

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/case-forge/cache-ttl-tracker/internal/state"
)

// The context figure just before a compaction. The transcript cannot supply
// it from the status line's tail read: a compaction is followed by hundreds of
// kilobytes of re-attached material, so the last real usage block is far out of
// reach. Instead every refresh that has a real figure keeps the latest one, one
// small file per session, written only when the figure changes, and a
// compaction shows the last one kept, in the same form as every other line
// ("context 612k/968k 63%"). It is the size the conversation had reached, not
// the new window, and the "compacted" heading beside it says so.

func lastContextPath(home, sessionID string) string {
	return filepath.Join(state.Dir(home), sessionID+".context")
}

// rememberContext keeps tokens as the session's latest real figure, if it
// differs from the one already kept. Best effort: a failure shows nothing.
func rememberContext(home, sessionID string, tokens int) {
	if tokens <= 0 || recallContext(home, sessionID) == tokens {
		return
	}
	path := lastContextPath(home, sessionID)
	if os.MkdirAll(filepath.Dir(path), 0o755) != nil {
		return
	}
	tmp := fmt.Sprintf("%s.%d", path, os.Getpid())
	if os.WriteFile(tmp, []byte(strconv.Itoa(tokens)), 0o644) != nil || os.Rename(tmp, path) != nil {
		_ = os.Remove(tmp)
	}
}

// recallContext is the figure rememberContext last kept, or 0 for none.
func recallContext(home, sessionID string) int {
	data, err := os.ReadFile(lastContextPath(home, sessionID))
	if err != nil {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || n <= 0 {
		return 0
	}
	return n
}
