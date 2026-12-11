package installer

import (
	"bytes"
	"os"
	"runtime"
	"strings"
	"testing"
)

func cacheBin(version string) string {
	return "/home/me/.claude/plugins/cache/caseforge/cache-ttl-tracker/" + version + "/bin"
}

func settingsFor(command string) string {
	return `{
  "model": "sonnet",
  "statusLine": {"type": "command", "command": ` + quote(command) + `, "refreshInterval": 1}
}
`
}

func TestAnUpdateMovesTheStatusLineToTheNewVersion(t *testing.T) {
	home := t.TempDir()
	original := settingsFor(StatusLineCommand(cacheBin("1.9.0")))
	path := writeSettings(t, home, original)

	var out bytes.Buffer
	SessionStart(home, cacheBin("1.10.0"), &out)

	got, _ := os.ReadFile(path)
	want := settingsFor(StatusLineCommand(cacheBin("1.10.0")))
	if string(got) != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if backup, _ := os.ReadFile(path + ".bak"); string(backup) != original {
		t.Error("no backup of the original")
	}
	if out.Len() != 0 {
		t.Errorf("should be silent, said: %s", out.String())
	}
}

func TestInstallAfterAnUpdateAlsoMovesIt(t *testing.T) {
	home := t.TempDir()
	path := writeSettings(t, home, settingsFor(StatusLineCommand(cacheBin("1.7.2"))))

	var out bytes.Buffer
	if err := Run(home, cacheBin("1.7.3"), &out); err != nil {
		t.Fatal(err)
	}

	got, _ := os.ReadFile(path)
	if !strings.Contains(string(got), "/1.7.3/") {
		t.Errorf("not moved:\n%s", got)
	}
}

func TestRepointLeavesEverythingElseAlone(t *testing.T) {
	clone := "/home/me/.claude/skills/cache-ttl-tracker/bin"
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	cases := map[string]struct{ current, binDir string }{
		"an older session must not move it back": {StatusLineCommand(cacheBin("1.7.3")), cacheBin("1.7.2")},
		"same version":                           {StatusLineCommand(cacheBin("1.7.2")), cacheBin("1.7.2")},
		"a git clone":                            {StatusLineCommand(clone), cacheBin("1.7.2")},
		"run from a git clone":                   {StatusLineCommand(cacheBin("1.7.2")), clone},
		"another tool":                           {"some-other-tool --render", cacheBin("1.7.2")},
		"a hand-edited wrapper":                  {"env TZ=UTC " + cacheBin("1.7.1") + "/cache-ttl-tracker" + suffix + " statusline | cat", cacheBin("1.7.2")},
	}
	for name, c := range cases {
		home := t.TempDir()
		original := settingsFor(c.current)
		path := writeSettings(t, home, original)
		if Repoint(home, c.binDir) {
			t.Errorf("%s: reported a change", name)
		}
		if got, _ := os.ReadFile(path); string(got) != original {
			t.Errorf("%s: modified the file:\n%s", name, got)
		}
	}
}
