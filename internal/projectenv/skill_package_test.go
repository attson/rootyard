package projectenv

import (
	"bytes"
	"context"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestParseLarkSkillPackageCatalog(t *testing.T) {
	got, err := parseLarkSkillPackage(
		[]byte("lark-cli version 1.0.100\n"),
		[]byte(`{
  "ok": true,
  "skills": [
    {"name":"lark-task","description":"Tasks","version":"1.0.0","metadata":{"requires":{"bins":["lark-cli"]}}},
    {"name":"lark-base","description":"Base","metadata":{"cliHelp":"lark-cli base --help"}}
  ],
  "count": 2
}`),
	)
	if err != nil {
		t.Fatal(err)
	}
	want := recognizedSkillPackage{
		ID:      "skill_package_2b1bdee8d1822b31a00566bc32fb42e2c9490d49fee63b4e48f299ad62ceeb4b",
		Name:    "Lark CLI",
		Source:  "cli:lark-cli",
		Version: "1.0.100",
		Members: []recognizedSkillPackageMember{{Name: "lark-base"}, {Name: "lark-task"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("package = %+v, want %+v", got, want)
	}
}

// Break: accepting malformed or ambiguous CLI output would persist a package
// relationship that is not backed by an authoritative catalog.
func TestParseLarkSkillPackageRejectsInvalidCatalogs(t *testing.T) {
	for _, tc := range []struct {
		name, version, catalog string
	}{
		{"invalid version", "1.0.100", `{"ok":true,"skills":[],"count":0}`},
		{"blank version", "lark-cli version  ", `{"ok":true,"skills":[],"count":0}`},
		{"unsuccessful catalog", "lark-cli version 1.0.100", `{"ok":false,"skills":[],"count":0}`},
		{"blank member", "lark-cli version 1.0.100", `{"ok":true,"skills":[{"name":" "}],"count":1}`},
		{"duplicate member", "lark-cli version 1.0.100", `{"ok":true,"skills":[{"name":"lark-task"},{"name":"lark-task"}],"count":2}`},
		{"count mismatch", "lark-cli version 1.0.100", `{"ok":true,"skills":[{"name":"lark-task"}],"count":2}`},
		{"unknown field", "lark-cli version 1.0.100", `{"ok":true,"skills":[],"count":0,"future":true}`},
		{"trailing JSON", "lark-cli version 1.0.100", `{"ok":true,"skills":[],"count":0} {}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := parseLarkSkillPackage([]byte(tc.version), []byte(tc.catalog)); err == nil {
				t.Fatal("invalid Lark catalog accepted")
			}
		})
	}
}

// Break: the trusted recognizer must never let catalog data choose an
// executable or arguments.
func TestRecognizeLarkSkillPackageUsesOnlyFixedCommands(t *testing.T) {
	calls := []string{}
	pkg, found, err := recognizeLarkSkillPackage(
		context.Background(),
		func(name string) (string, error) {
			if name != "lark-cli" {
				t.Fatalf("looked up executable %q", name)
			}
			return "/trusted/lark-cli", nil
		},
		func(_ context.Context, executable string, args ...string) ([]byte, error) {
			calls = append(calls, executable+" "+strings.Join(args, " "))
			if reflect.DeepEqual(args, []string{"--version"}) {
				return []byte("lark-cli version 1.0.100\n"), nil
			}
			return []byte(`{"ok":true,"skills":[{"name":"lark-task"}],"count":1}`), nil
		},
	)
	if err != nil || !found || pkg.Version != "1.0.100" {
		t.Fatalf("recognition = %+v found=%v err=%v", pkg, found, err)
	}
	want := []string{"/trusted/lark-cli --version", "/trusted/lark-cli skills list"}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("commands = %v, want %v", calls, want)
	}
}

func TestSkillPackageCommandHelper(t *testing.T) {
	marker := -1
	for index, arg := range os.Args {
		if arg == "skill-package-command-helper" {
			marker = index
			break
		}
	}
	if marker < 0 || marker+1 >= len(os.Args) {
		return
	}
	switch os.Args[marker+1] {
	case "sleep":
		time.Sleep(time.Second)
	case "flood":
		_, _ = os.Stdout.Write(bytes.Repeat([]byte("x"), skillPackageCommandOutputLimit+1))
	}
	os.Exit(0)
}

// Break: a hung or noisy trusted CLI can otherwise stall scanning or consume
// unbounded memory.
func TestSkillPackageCommandEnforcesTimeoutAndOutputLimit(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel()
	_, err := runSkillPackageCommand(ctx, os.Args[0], "-test.run=TestSkillPackageCommandHelper", "--", "skill-package-command-helper", "sleep")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timeout error = %v", err)
	}

	_, err = runSkillPackageCommand(context.Background(), os.Args[0], "-test.run=TestSkillPackageCommandHelper", "--", "skill-package-command-helper", "flood")
	if err == nil || !strings.Contains(err.Error(), "output limit") {
		t.Fatalf("output limit error = %v", err)
	}
}
