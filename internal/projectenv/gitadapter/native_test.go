package gitadapter

import (
	"context"
	"rootyard/internal/projectenv"
	"strings"
	"testing"
)

// Break: global publication erases unmanaged Git keys or edits included files.
func TestNativeSettingsPreserveUnmanagedGit(t *testing.T) {
	a := New()
	target := projectenv.Target{Adapter: "git", ConfigPath: "/fixture/gitconfig"}
	data := []byte("# keep\n[user]\n name = Old\n[core]\n editor = vim\n[include]\n path = /not/read/or/written\n")
	snapshot, err := a.InspectNativeSettings(context.Background(), target, data, true)
	if err != nil {
		t.Fatal(err)
	}
	resolved := projectenv.ResolvedEnvironment{Git: map[string]projectenv.ResolvedField{"user.name": {Intent: projectenv.FieldIntent{Mode: projectenv.ModeSet, Value: "New"}}}}
	plan := a.Plan(resolved, snapshot)
	output, err := a.BuildNativeSettings(context.Background(), plan, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(output), "New") || !strings.Contains(string(output), "editor = vim") || !strings.Contains(string(output), "path = /not/read/or/written") {
		t.Fatalf("output: %s", output)
	}
	current, err := a.InspectNativeSettings(context.Background(), target, output, true)
	if err != nil || current.Values["user.name"][0].Value != "New" {
		t.Fatalf("current: %+v %v", current, err)
	}
}
