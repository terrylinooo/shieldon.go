package shieldon

import "testing"

func TestUserAgentNamesTheLibraryAndVersion(t *testing.T) {
	if got, want := UserAgent(), "shieldon.go/"+Version; got != want {
		t.Fatalf("UserAgent() = %q, want %q", got, want)
	}
}
