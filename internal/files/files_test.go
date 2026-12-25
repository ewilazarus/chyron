package files

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteThenRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "deep", "er", "x.json")
	if err := WriteJSON(path, map[string]int{"a": 1}); err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	if err := ReadJSON(path, &got); err != nil || got["a"] != 1 {
		t.Fatalf("got %v, %v", got, err)
	}
	info, _ := os.Stat(path)
	if os.PathSeparator == '/' && info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v, want 0600", info.Mode().Perm())
	}
	if entries, _ := os.ReadDir(filepath.Dir(path)); len(entries) != 1 {
		t.Errorf("left something behind: %v", entries)
	}
}

func TestAMissingFileIsFine(t *testing.T) {
	got := 7
	if err := ReadJSON(filepath.Join(t.TempDir(), "none"), &got); err != nil || got != 7 {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestABrokenFileIsKeptAside(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.json")
	os.WriteFile(path, []byte("{oops"), 0o600)
	got := map[string]int{}
	if err := ReadJSON(path, &got); err == nil {
		t.Error("no error for a broken file")
	}
	if b, _ := os.ReadFile(path + ".broken"); string(b) != "{oops" {
		t.Errorf("kept %q", b)
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("the broken file is still in place")
	}
}
