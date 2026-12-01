package projectenv

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// Break: a path mismatch grants the caller the simulated administrator identity
// even though no trusted constructor supplied an isolated system root.
func TestInstalledSystemConfiguredMismatchCannotSelectCaller(t *testing.T) {
	native, err := nativeSystemSkillsPath()
	if err != nil {
		t.Fatal(err)
	}
	strict, err := installedSystemPolicyFor(native)
	if err != nil {
		t.Fatal(err)
	}
	mismatched, err := installedSystemPolicyFor(filepath.Join(t.TempDir(), "system", "skills"))
	if err != nil || !reflect.DeepEqual(mismatched, strict) {
		t.Fatalf("configured mismatch selected caller policy: got %+v, want %+v; %v", mismatched, strict, err)
	}
	if safeWindowsSystemSnapshotPolicy("S-1-5-21-1000", nil, mismatched.windowsOwner) {
		t.Fatal("configured mismatch accepted the ordinary Windows owner")
	}
}

func TestInstalledSystemProductionStoreDoesNotInheritInjectedAuthority(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("ordinary owner regression requires an unelevated caller")
	}
	s, target, _ := installedSystemFixture(t)
	before := oneTargetPlan(t, s, target.ID)
	if before.AuthorizationRequired {
		t.Fatal("explicit constructor fixture was not trusted")
	}
	// Persisted roots and later path changes carry no constructor capability.
	roots := s.store.targetPaths
	s.store = NewStore(s.store.paths.Config)
	s.store.targetPaths = roots
	plan := oneTargetPlan(t, s, target.ID)
	if len(plan.Blockers) != 0 || !plan.AuthorizationRequired || plan.Skills.Changes[0].Operation != SkillReplaceSnapshot {
		t.Fatalf("production Store accepted caller-owned configured tree: %+v", plan)
	}
}

func installedSystemFixture(t *testing.T) (*Service, ManagedTarget, privilegedRoots) {
	t.Helper()
	s, target, roots := systemFixture(t)
	source := artifactFixture(t)
	artifactWrite(t, source, "tools/run.sh", "#!/bin/sh\nexit 0\n", 0755)
	resource, _, err := NewSkillArtifactStore(s.store.paths).Import(context.Background(), source, nil)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := s.store.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.store.Update(context.Background(), doc.Revision, func(config *Config) error {
		config.Resources.Skills = append(config.Resources.Skills, resource)
		config.Presets[0].SkillIDs = []string{resource.ID}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	s.privilegedWriter = privilegedWriterFunc(func(ctx context.Context, request PrivilegedRequest) error {
		return applyPrivilegedRequest(ctx, roots, request)
	})
	if result := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, target.ID)})[0]; result.Status != TargetApplySuccess {
		t.Fatalf("install snapshot: %+v", result)
	}
	return s, target, roots
}

func TestInstalledSystemSecurityRejectsIdentityReplacement(t *testing.T) {
	for _, kind := range []string{"file", "directory"} {
		t.Run(kind, func(t *testing.T) {
			root := targetTestDirectory(t)
			name := filepath.Join(root, "entry")
			if kind == "directory" {
				artifactWrite(t, name, "file", "initial", 0644)
			} else {
				artifactWrite(t, root, "entry", "initial", 0644)
			}
			ctx := &systemSecuritySwapContext{Context: context.Background(), swap: func() {
				if err := os.Rename(name, name+"-saved"); err != nil {
					t.Fatal(err)
				}
				if kind == "directory" {
					artifactWrite(t, name, "file", "outside", 0644)
				} else {
					artifactWrite(t, root, "entry", "outside", 0644)
				}
			}}
			if _, err := inspectSystemSecurityPath(ctx, root, root); err == nil {
				t.Fatal("security inspection accepted a replaced entry")
			}
			path := name
			if kind == "directory" {
				path = filepath.Join(name, "file")
			}
			if data, err := os.ReadFile(path); err != nil || string(data) != "outside" {
				t.Fatalf("inspection changed the replacement: %q, %v", data, err)
			}
		})
	}
}

// The second context check is after opening the first child handle and before
// reading its policy. The enclosing parent must reject that path's replacement.
type systemSecuritySwapContext struct {
	context.Context
	checks int
	swap   func()
}

func (ctx *systemSecuritySwapContext) Err() error {
	ctx.checks++
	if ctx.checks == 2 {
		ctx.swap()
	}
	return nil
}

func TestInstalledSystemWindowsPolicy(t *testing.T) {
	const admin, system, caller, readers = "S-1-5-32-544", "S-1-5-18", "S-1-5-21-1000", "S-1-5-32-545"
	read := []systemWindowsACE{{kind: 0, sid: admin, mask: 0x10000000}, {kind: 0, sid: readers, mask: 0x80000000 | 0x20000000}}
	for _, owner := range []string{admin, system} {
		if !safeWindowsSystemSnapshotPolicy(owner, read, "") {
			t.Fatalf("administrator-owned read-only policy rejected: %s", owner)
		}
	}
	if safeWindowsSystemSnapshotPolicy(caller, read, "") {
		t.Fatal("production policy accepted the current ordinary caller as owner")
	}
	if !safeWindowsSystemSnapshotPolicy(caller, read, caller) {
		t.Fatal("trusted temporary-root owner exception rejected")
	}
	for name, mask := range map[string]uint32{"write-data": 0x2, "append-or-child": 0x4, "write-ea": 0x10, "delete-child": 0x40, "write-attributes": 0x100, "delete": 0x10000, "write-dacl": 0x40000, "write-owner": 0x80000, "generic-write": 0x40000000, "all": 0x10000000, "unknown": 0x00400000} {
		t.Run(name, func(t *testing.T) {
			for _, flags := range []uint8{0, 0x08} {
				entries := append(append([]systemWindowsACE{}, read...), systemWindowsACE{kind: 0, flags: flags, sid: readers, mask: mask})
				if safeWindowsSystemSnapshotPolicy(admin, entries, "") {
					t.Fatalf("mutation-capable DACL accepted: mask=%x flags=%x", mask, flags)
				}
			}
		})
	}
	for _, kind := range []uint8{2, 5, 9, 11, 255} {
		if safeWindowsSystemSnapshotPolicy(admin, []systemWindowsACE{{kind: kind, sid: readers, mask: 0x80000000}}, "") {
			t.Fatalf("unsupported ACE accepted: %d", kind)
		}
	}
	for _, flags := range []uint8{0x20, 0x40, 0x80} {
		if safeWindowsSystemSnapshotPolicy(admin, []systemWindowsACE{{kind: 0, flags: flags, sid: readers, mask: 0x80000000}}, "") {
			t.Fatalf("unsupported allow ACE flags accepted: %x", flags)
		}
	}
	if !safeWindowsSystemSnapshotPolicy(admin, []systemWindowsACE{{kind: 1, sid: readers, mask: 0x10000000}}, "") {
		t.Fatal("deny entry misclassified as a mutation grant")
	}
}
