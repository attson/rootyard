package projectenv

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSkillDiscoveryPathsPersistNormalizedProjectRelativePaths(t *testing.T) {
	service, configPath := newTestEnvironmentService(t)
	ctx := context.Background()

	initial, err := service.GetSkillDiscoveryPaths(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if initial.Revision == "" || !reflect.DeepEqual(initial.BuiltInPaths, []string{".agents/skills", ".claude/skills"}) || len(initial.CustomPaths) != 0 {
		t.Fatalf("initial = %+v", initial)
	}

	saved, err := service.SaveSkillDiscoveryPaths(ctx, SaveSkillDiscoveryPathsRequest{
		Revision: initial.Revision,
		Paths:    []string{" tools\\agent-skills ", ".cursor/skills"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"tools/agent-skills", ".cursor/skills"}
	if !reflect.DeepEqual(saved.Config.SkillDiscoveryPaths, want) {
		t.Fatalf("saved paths = %#v", saved.Config.SkillDiscoveryPaths)
	}

	reloaded := NewService(configPath)
	view, err := reloaded.GetSkillDiscoveryPaths(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if view.Revision != saved.Revision || !reflect.DeepEqual(view.BuiltInPaths, initial.BuiltInPaths) || !reflect.DeepEqual(view.CustomPaths, want) {
		t.Fatalf("reloaded = %+v", view)
	}
	if _, err := reloaded.SaveSkillDiscoveryPaths(ctx, SaveSkillDiscoveryPathsRequest{Revision: initial.Revision, Paths: []string{"other/skills"}}); !IsCode(err, ErrEnvironmentStale) {
		t.Fatalf("stale err = %v", err)
	}
}

func TestSkillDiscoveryPathsRejectUnsafeAndDuplicatePaths(t *testing.T) {
	tests := []struct {
		name  string
		paths []string
	}{
		{name: "empty", paths: []string{""}},
		{name: "current", paths: []string{"."}},
		{name: "unix absolute", paths: []string{"/tmp/skills"}},
		{name: "windows volume", paths: []string{`C:\\skills`}},
		{name: "windows UNC", paths: []string{`\\\\server\\skills`}},
		{name: "parent segment", paths: []string{"tools/../skills"}},
		{name: "dot segment", paths: []string{"tools/./skills"}},
		{name: "empty segment", paths: []string{"tools//skills"}},
		{name: "glob star", paths: []string{"tools/*/skills"}},
		{name: "glob question", paths: []string{"tools/?kills"}},
		{name: "glob class", paths: []string{"tools/[ab]/skills"}},
		{name: "built in agents", paths: []string{".agents/skills"}},
		{name: "built in claude", paths: []string{".claude/skills"}},
		{name: "normalized duplicate", paths: []string{"tools\\skills", "tools/skills"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			service, configPath := newTestEnvironmentService(t)
			ctx := context.Background()
			view, err := service.GetSkillDiscoveryPaths(ctx)
			if err != nil {
				t.Fatal(err)
			}
			_, err = service.SaveSkillDiscoveryPaths(ctx, SaveSkillDiscoveryPathsRequest{Revision: view.Revision, Paths: tc.paths})
			if !IsCode(err, ErrInvalidEnvironment) {
				t.Fatalf("err = %v", err)
			}
			doc, loadErr := NewStore(configPath).Load(ctx)
			if loadErr != nil {
				t.Fatal(loadErr)
			}
			if len(doc.Config.SkillDiscoveryPaths) != 0 {
				t.Fatalf("invalid save changed paths: %#v", doc.Config.SkillDiscoveryPaths)
			}
		})
	}
}

func TestValidateConfigRejectsManuallyEditedInvalidSkillDiscoveryPath(t *testing.T) {
	cfg := emptyConfig()
	cfg.SkillDiscoveryPaths = []string{"tools/../outside"}
	if err := ValidateConfig(cfg); !IsCode(err, ErrInvalidEnvironment) {
		t.Fatalf("err = %v", err)
	}
}

func TestProjectDiscoveryPathComparisonFoldsCaseOnWindows(t *testing.T) {
	left := filepath.Join("root", "tools", "Agent-Skills")
	right := filepath.Join("root", "tools", "agent-skills")
	if sameProjectDiscoveryPath(left, right, false) {
		t.Fatal("case-sensitive path comparison unexpectedly matched")
	}
	if !sameProjectDiscoveryPath(left, right, true) {
		t.Fatal("Windows path comparison did not fold case")
	}
}
