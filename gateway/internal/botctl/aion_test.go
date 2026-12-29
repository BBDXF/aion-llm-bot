package botctl

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestFileRunnerAppendsInboxCommands(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bot-commands.txt")
	r := FileRunner{Path: path}
	ctx := context.Background()
	if err := r.Exec(ctx, "Lorn", "follow"); err != nil {
		t.Fatalf("follow: %v", err)
	}
	if err := r.Exec(ctx, "Lorn", "stay"); err != nil {
		t.Fatalf("stay: %v", err)
	}
	if err := r.Exec(ctx, "Lorn", "roam"); err != nil {
		t.Fatalf("roam: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	got := string(data)
	// follow and stay both break off the fight (a grouped bot follows its
	// leader by itself); roam toggles autonomy.
	want := "stop Lorn\nstop Lorn\nauto Lorn\n"
	if got != want {
		t.Fatalf("inbox = %q, want %q", got, want)
	}
}

func TestFileRunnerRefusesInjectionAndUnknownModes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bot-commands.txt")
	r := FileRunner{Path: path}
	ctx := context.Background()
	if err := r.Exec(ctx, "Lorn\nclear 210010000", "follow"); err == nil {
		t.Fatal("a newline in the name must be refused")
	}
	if err := r.Exec(ctx, "Lorn", "rm -rf /"); err == nil {
		t.Fatal("an unknown mode must be refused")
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("nothing should have been written")
	}
}
