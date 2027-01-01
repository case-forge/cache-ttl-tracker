package main

import (
	"encoding/json"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
)

func repoFile(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile("../../" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// The release is named after plugin.json's version, and the changelog's first heading is what people read about it.
func TestTheNewestChangelogEntryIsTheReleasedVersion(t *testing.T) {
	var manifest struct{ Version string }
	if err := json.Unmarshal([]byte(repoFile(t, ".claude-plugin/plugin.json")), &manifest); err != nil {
		t.Fatal(err)
	}
	first := regexp.MustCompile(`(?m)^## (\S+)`).FindStringSubmatch(repoFile(t, "CHANGELOG.md"))
	if first == nil || first[1] != manifest.Version {
		t.Errorf("CHANGELOG.md starts at %v, plugin.json says %s", first, manifest.Version)
	}
}

// The dispatcher asks for a binary by system and processor; the Makefile decides which ones a release has.
func TestEveryPlatformTheDispatcherNamesIsBuilt(t *testing.T) {
	line := regexp.MustCompile(`(?m)^PLATFORMS := (.+)$`).FindStringSubmatch(repoFile(t, "Makefile"))
	if line == nil {
		t.Fatal("the Makefile has no PLATFORMS line")
	}
	built := strings.Fields(line[1])
	script := repoFile(t, "bin/cache-ttl-tracker")
	names := func(variable string) []string {
		seen := map[string]bool{}
		for _, m := range regexp.MustCompile(`\) +`+variable+`=(\w+) ;;`).FindAllStringSubmatch(script, -1) {
			seen[m[1]] = true
		}
		var out []string
		for name := range seen {
			out = append(out, name)
		}
		return out
	}
	var wanted []string
	for _, system := range names("os") {
		for _, processor := range names("arch") {
			wanted = append(wanted, system+"/"+processor)
		}
	}
	sort.Strings(built)
	sort.Strings(wanted)
	if got, want := strings.Join(built, " "), strings.Join(wanted, " "); got != want {
		t.Errorf("the Makefile builds %q, the dispatcher can ask for %q", got, want)
	}
}

// The dispatcher downloads from this repository; plugin.json tells people where it is.
func TestTheDispatcherDownloadsFromTheRepositoryInTheManifest(t *testing.T) {
	var manifest struct{ Repository string }
	if err := json.Unmarshal([]byte(repoFile(t, ".claude-plugin/plugin.json")), &manifest); err != nil {
		t.Fatal(err)
	}
	slug := regexp.MustCompile(`(?m)^repo="([^"]+)"`).FindStringSubmatch(repoFile(t, "bin/cache-ttl-tracker"))
	if slug == nil || manifest.Repository != "https://github.com/"+slug[1] {
		t.Errorf("the dispatcher uses %v, plugin.json says %s", slug, manifest.Repository)
	}
}
