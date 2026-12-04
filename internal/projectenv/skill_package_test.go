package projectenv

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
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

func TestParseLarkSkillLockCatalog(t *testing.T) {
	got, found, err := parseLarkSkillLock([]byte(`{
  "version": 3,
  "skills": {
    "lark-task": {
      "source": "open.feishu.cn",
      "sourceType": "well-known",
      "sourceUrl": "https://open.feishu.cn/lark-cli/skills/regular/.well-known/agent-skills/lark-task.tar.gz",
      "sourceBaseUrl": "https://open.feishu.cn/lark-cli/skills/regular"
    },
    "other": {
      "source": "example.com",
      "sourceType": "well-known",
      "sourceUrl": "https://example.com/other.tar.gz",
      "sourceBaseUrl": "https://example.com"
    },
    "lark-base": {
      "source": "open.feishu.cn",
      "sourceType": "well-known",
      "sourceUrl": "https://open.feishu.cn/lark-cli/skills/regular/.well-known/agent-skills/lark-base.tar.gz",
      "sourceBaseUrl": "https://open.feishu.cn/lark-cli/skills/regular"
    }
  },
  "dismissed": {}
}`))
	if err != nil || !found {
		t.Fatalf("lock recognition found=%v err=%v", found, err)
	}
	want := recognizedSkillPackage{
		ID:      "skill_package_2b1bdee8d1822b31a00566bc32fb42e2c9490d49fee63b4e48f299ad62ceeb4b",
		Name:    "Lark CLI",
		Source:  "cli:lark-cli",
		Members: []recognizedSkillPackageMember{{Name: "lark-base"}, {Name: "lark-task"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("package = %+v, want %+v", got, want)
	}
}

func TestParseLarkSkillLockRejectsUnverifiedOfficialMembers(t *testing.T) {
	for _, tc := range []struct {
		name string
		lock string
	}{
		{"unsupported schema", `{"version":2,"skills":{},"dismissed":{}}`},
		{"missing skills object", `{"version":3,"skills":null,"dismissed":{}}`},
		{"wrong source", `{"version":3,"skills":{"lark-task":{"source":"example.com","sourceType":"well-known","sourceUrl":"https://open.feishu.cn/lark-cli/skills/regular/.well-known/agent-skills/lark-task.tar.gz","sourceBaseUrl":"https://open.feishu.cn/lark-cli/skills/regular"}},"dismissed":{}}`},
		{"wrong source type", `{"version":3,"skills":{"lark-task":{"source":"open.feishu.cn","sourceType":"git","sourceUrl":"https://open.feishu.cn/lark-cli/skills/regular/.well-known/agent-skills/lark-task.tar.gz","sourceBaseUrl":"https://open.feishu.cn/lark-cli/skills/regular"}},"dismissed":{}}`},
		{"wrong base", `{"version":3,"skills":{"lark-task":{"source":"open.feishu.cn","sourceType":"well-known","sourceUrl":"https://open.feishu.cn/lark-cli/skills/regular/.well-known/agent-skills/lark-task.tar.gz","sourceBaseUrl":"https://open.feishu.cn/other"}},"dismissed":{}}`},
		{"wrong archive", `{"version":3,"skills":{"lark-task":{"source":"open.feishu.cn","sourceType":"well-known","sourceUrl":"https://open.feishu.cn/lark-cli/skills/regular/.well-known/agent-skills/other.tar.gz","sourceBaseUrl":"https://open.feishu.cn/lark-cli/skills/regular"}},"dismissed":{}}`},
		{"unsafe name", `{"version":3,"skills":{"../lark-task":{"source":"open.feishu.cn","sourceType":"well-known","sourceUrl":"https://open.feishu.cn/lark-cli/skills/regular/.well-known/agent-skills/../lark-task.tar.gz","sourceBaseUrl":"https://open.feishu.cn/lark-cli/skills/regular"}},"dismissed":{}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := parseLarkSkillLock([]byte(tc.lock)); err == nil {
				t.Fatal("invalid Lark lock accepted")
			}
		})
	}
}

func TestRecognizeLarkSkillPackageFallsBackOnlyWhenCLIIsMissing(t *testing.T) {
	lock := []byte(`{"version":3,"skills":{"lark-task":{"source":"open.feishu.cn","sourceType":"well-known","sourceUrl":"https://open.feishu.cn/lark-cli/skills/regular/.well-known/agent-skills/lark-task.tar.gz","sourceBaseUrl":"https://open.feishu.cn/lark-cli/skills/regular"}},"dismissed":{}}`)
	read := false
	pkg, found, err := recognizeLarkSkillPackageWithFallback(
		context.Background(),
		func(string) (string, error) { return "", exec.ErrNotFound },
		func(context.Context, string, ...string) ([]byte, error) { t.Fatal("ran missing CLI"); return nil, nil },
		func(context.Context) ([]byte, error) { read = true; return lock, nil },
	)
	if err != nil || !found || !read || pkg.Version != "" || len(pkg.Members) != 1 {
		t.Fatalf("fallback = %+v found=%v read=%v err=%v", pkg, found, read, err)
	}

	read = false
	_, found, err = recognizeLarkSkillPackageWithFallback(
		context.Background(),
		func(string) (string, error) { return "/trusted/lark-cli", nil },
		func(context.Context, string, ...string) ([]byte, error) { return nil, errors.New("broken CLI") },
		func(context.Context) ([]byte, error) { read = true; return lock, nil },
	)
	if err == nil || found || read {
		t.Fatalf("CLI failure fallback found=%v read=%v err=%v", found, read, err)
	}

	read = false
	pkg, found, err = recognizeLarkSkillPackageWithFallback(
		context.Background(),
		func(string) (string, error) { return "/trusted/lark-cli", nil },
		func(_ context.Context, _ string, args ...string) ([]byte, error) {
			if reflect.DeepEqual(args, []string{"--version"}) {
				return []byte("lark-cli version 1.0.100\n"), nil
			}
			return []byte(`{"ok":true,"skills":[{"name":"lark-task"}],"count":1}`), nil
		},
		func(context.Context) ([]byte, error) { read = true; return nil, errors.New("must not read lock") },
	)
	if err != nil || !found || read || pkg.Version != "1.0.100" {
		t.Fatalf("CLI priority = %+v found=%v read=%v err=%v", pkg, found, read, err)
	}
}

func TestReadLarkSkillLockRejectsLinksAndOversizedFiles(t *testing.T) {
	canonicalTempDir := func() string {
		root, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		return root
	}

	outside := filepath.Join(canonicalTempDir(), ".skill-lock.json")
	if err := os.WriteFile(outside, []byte(`{"version":3,"skills":{},"dismissed":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	linked := filepath.Join(canonicalTempDir(), ".skill-lock.json")
	if err := os.Symlink(outside, linked); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := readLarkSkillLock(context.Background(), linked); err == nil {
		t.Fatal("linked lock accepted")
	}

	oversized := filepath.Join(canonicalTempDir(), ".skill-lock.json")
	if err := os.WriteFile(oversized, bytes.Repeat([]byte("x"), larkSkillPackageLockLimit+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readLarkSkillLock(context.Background(), oversized); err == nil || !strings.Contains(err.Error(), "maximum") {
		t.Fatalf("oversized lock error = %v", err)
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
