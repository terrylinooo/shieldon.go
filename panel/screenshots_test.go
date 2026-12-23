package panel

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestScreenshotsScriptServesEveryScreen checks that
// scripts/panel-screenshots.sh, run without arguments, takes the
// screenshot of every page whose screen case the replay test takes in
// (screens), and of no other page: PANEL.md says it compares every page
// served.
func TestScreenshotsScriptServesEveryScreen(t *testing.T) {
	script, err := os.ReadFile(filepath.Join("..", "scripts", "panel-screenshots.sh"))
	if err != nil {
		t.Fatal(err)
	}
	served := regexp.MustCompile(`(?m)^SERVED="([^"]*)"$`).FindSubmatch(script)
	if served == nil {
		t.Fatal(`scripts/panel-screenshots.sh has no SERVED="..." line`)
	}
	if !strings.Contains(string(script), `PAGES="${1:-$SERVED}"`) {
		t.Error("scripts/panel-screenshots.sh does not default to SERVED")
	}
	var config struct {
		Pages []struct {
			Name string `json:"name"`
			Case string `json:"case"`
		} `json:"pages"`
	}
	readJSON(t, filepath.Join(contractDir, "screenshots", "pages.json"), &config)
	var want []string
	for _, page := range config.Pages {
		if slices.Contains(screens, page.Case+".json") {
			want = append(want, page.Name)
		}
	}
	got := strings.Split(string(served[1]), ",")
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("SERVED = %v, want the pages of the screen cases %v", got, want)
	}
}
