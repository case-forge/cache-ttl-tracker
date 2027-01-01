package statusline

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// The README and docs/how-it-works.md give people the numbers the program uses. Each sentence is built here from the
// program's own constants, so changing a number without its sentence fails.
func TestTheDocumentedNumbersAreTheProgramsOwn(t *testing.T) {
	k := func(tokens int) string { return fmt.Sprintf("%dK", tokens/1000) }
	dollars := []string{"no", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine"}[rewriteMaxTier]
	idle := IdleCompactAfterSeconds / 60
	sooner := 100 - 100*IdleCompactAfterSeconds/OneHourSeconds
	for file, sentences := range map[string][]string{
		"docs/how-it-works.md": {
			fmt.Sprintf("about %s tokens below its autocompact window", k(AutoCompactHeadroomTokens)),
			fmt.Sprintf("otherwise assumes %s", k(AutoCompactDefaultTokens)),
			fmt.Sprintf("On versions before %s it uses the model's whole window", AutoCompactDefaultVersion),
			fmt.Sprintf("a request over %s tokens", k(rewriteMinContext)),
			fmt.Sprintf("one `$` for every %s tokens, rounded up, to a maximum of %s", k(rewriteTierTokens), dollars),
			fmt.Sprintf("From version %s, Claude Code compacts a conversation of %s tokens or more after about %d idle minutes", IdleCompactMinVersion, k(IdleCompactDefaultMinToks), idle),
			fmt.Sprintf("The clock then counts to %d minutes, so each colour arrives %d%% sooner", idle, sooner),
			fmt.Sprintf("| Red (`cold`) | %d min and over | %d min and over |", OneHourSeconds/60, FiveMinSeconds/60),
		},
		"README.md": {
			fmt.Sprintf("one `$` for every %s tokens", k(rewriteTierTokens)),
			fmt.Sprintf("idle for about %d minutes, so the clock counts to that instead of %d", idle, OneHourSeconds/60),
			"`$` to `" + strings.Repeat("$", rewriteMaxTier) + "`",
		},
	} {
		text, err := os.ReadFile("../../" + file)
		if err != nil {
			t.Fatal(err)
		}
		for _, sentence := range sentences {
			if !strings.Contains(string(text), sentence) {
				t.Errorf("%s no longer says %q", file, sentence)
			}
		}
	}
}
