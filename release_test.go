package shieldon_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	shieldon "github.com/terrylinooo/shieldon.go"
)

// PHP ReleaseTest: "names the release the changelog lists last"
func TestNamesTheReleaseTheChangelogListsLast(t *testing.T) {
	changelog, err := os.ReadFile("CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	match := regexp.MustCompile(`(?m)^## \[(\d+\.\d+\.\d+)\]`).FindSubmatch(changelog)
	if match == nil || string(match[1]) != shieldon.Version {
		t.Errorf("the last release in CHANGELOG.md is %q, shieldon.Version is %q", match, shieldon.Version)
	}
}

// PHP ReleaseTest: "suggests packages for classes that exist". Go modules
// have no composer.json "suggest"; the counterpart is that every package
// of this module the README and the docs import exists.
func TestDocumentsPackagesThatExist(t *testing.T) {
	files, err := filepath.Glob("docs/guide/*.md")
	if err != nil {
		t.Fatal(err)
	}
	files = append(files, "README.md")
	// Import paths, quoted as in Go code: links to the repository are not.
	pattern := regexp.MustCompile(`"github\.com/terrylinooo/shieldon\.go((?:/[a-z][a-z0-9]*)*)"`)
	found := 0
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, match := range pattern.FindAllStringSubmatch(string(data), -1) {
			found++
			dir := "." + match[1]
			sources, _ := filepath.Glob(filepath.Join(dir, "*.go"))
			if len(sources) == 0 || strings.Contains(match[1], "internal") {
				t.Errorf("%s imports %s, which is not a public package of this module", file, match[0])
			}
		}
	}
	if found == 0 {
		t.Error("the docs import no package")
	}
}
