package installer

import (
	"bytes"
	"encoding/json"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// A marketplace install lives in a folder named after its version:
// .../plugins/cache/<marketplace>/cache-ttl-tracker/<version>/bin/...
// A statusLine entry saved by one version therefore keeps running that
// version after an update, until Claude Code deletes the folder.
var cachedCommand = regexp.MustCompile(
	`^(.*/plugins/cache/[^/]+/cache-ttl-tracker/)(\d+)\.(\d+)\.(\d+)/bin/cache-ttl-tracker(?:-windows-[a-z0-9]+\.exe)? statusline$`)

// Repoint moves our own statusLine command from an older marketplace copy to
// the one in binDir, and reports whether it did. It changes that one string
// and nothing else. Anything it did not itself write (another tool's status
// line, a git clone, a hand-edited command, a newer version) is left alone.
func Repoint(home, binDir string) bool {
	path := SettingsPath(home)
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var settings struct {
		StatusLine struct {
			Command string `json:"command"`
		} `json:"statusLine"`
	}
	if json.Unmarshal(raw, &settings) != nil {
		return false
	}
	old, want := settings.StatusLine.Command, StatusLineCommand(binDir)
	from, to := cachedCommand.FindStringSubmatch(old), cachedCommand.FindStringSubmatch(want)
	if from == nil || to == nil || from[1] != to[1] || !newer(to[2:5], from[2:5]) {
		return false
	}

	quotedOld, quotedNew := quote(old), quote(want)
	if strings.Count(string(raw), quotedOld) != 1 {
		return false
	}
	updated := []byte(strings.Replace(string(raw), quotedOld, quotedNew, 1))
	if !json.Valid(updated) {
		return false
	}
	if os.WriteFile(path+".bak", raw, 0o600) != nil {
		return false
	}
	return os.WriteFile(path, updated, 0o600) == nil
}

// quote is a JSON string as Claude Code writes it: <, > and & left as they are.
func quote(s string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return strings.TrimSuffix(b.String(), "\n")
}

// newer compares two major/minor/patch triples numerically, so 1.10.0 is
// newer than 1.9.0.
func newer(a, b []string) bool {
	for i := range a {
		x, _ := strconv.Atoi(a[i])
		y, _ := strconv.Atoi(b[i])
		if x != y {
			return x > y
		}
	}
	return false
}
