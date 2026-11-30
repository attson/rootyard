package projectenv

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type privilegedWriterFunc func(context.Context, PrivilegedRequest) error

func (f privilegedWriterFunc) Apply(ctx context.Context, r PrivilegedRequest) error { return f(ctx, r) }

func systemFixture(t *testing.T) (*Service, ManagedTarget, privilegedRoots) {
	t.Helper()
	s, doc, _, _ := targetPlanFixture(t, false)
	doc, err := s.UpdateTarget(context.Background(), UpdateTargetRequest{Revision: doc.Revision, ID: SystemTargetID, PresetID: stringPointer("preset")})
	if err != nil {
		t.Fatal(err)
	}
	target := doc.Config.Targets[1]
	artifactWrite(t, target.Path, "original/SKILL.md", "original system skill", 0640)
	roots := privilegedRootsFor(s.store.paths, target.Path)
	return s, target, roots
}

// Break: a cancelled prompt records history or creates an archive/native mutation.
func TestSystemApplyDenialChangesNothing(t *testing.T) {
	s, target, _ := systemFixture(t)
	before := filesystemSnapshot(t, target.Path)
	history, _ := s.TargetHistory(context.Background(), target.ID)
	s.privilegedWriter = privilegedWriterFunc(func(context.Context, PrivilegedRequest) error { return newError(ErrAuthorizationDenied, "denied", "") })
	result := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, target.ID)})[0]
	if result.Status != TargetApplyBlocked || len(result.Issues) != 1 || result.Issues[0].Code != ErrAuthorizationDenied {
		t.Fatalf("result = %+v", result)
	}
	if !reflect.DeepEqual(before, filesystemSnapshot(t, target.Path)) {
		t.Fatal("denial changed native state")
	}
	after, _ := s.TargetHistory(context.Background(), target.ID)
	if !reflect.DeepEqual(history, after) {
		t.Fatal("denial changed history")
	}
	if entries, _ := os.ReadDir(s.store.paths.Archives); len(entries) != 0 {
		t.Fatalf("denial created archives: %v", entries)
	}
}

const privilegedSkillMarkdown = "---\nname: New\n---\nNew instructions\n"

func privilegedFixture(t *testing.T) (privilegedRoots, PrivilegedRequest) {
	t.Helper()
	base := targetTestDirectory(t)
	roots := privilegedRootsFor(PathsForConfig(filepath.Join(base, "config.json")), filepath.Join(base, "system", "skills"))
	source := filepath.Join(roots.Staging, "apply_test", SystemTargetID, "native")
	artifactWrite(t, source, "new/SKILL.md", privilegedSkillMarkdown, 0644)
	artifactWrite(t, roots.Native, "old/SKILL.md", "old", 0640)
	fp, err := privilegedFingerprint(context.Background(), roots.Native)
	if err != nil {
		t.Fatal(err)
	}
	sfp, err := privilegedFingerprint(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := NewSkillArtifactStore(Paths{}).Inspect(context.Background(), filepath.Join(source, "new"))
	if err != nil {
		t.Fatal(err)
	}
	security, err := systemSecurityFingerprint(context.Background(), roots.Native)
	if err != nil {
		t.Fatal(err)
	}
	return roots, PrivilegedRequest{Skills: []PrivilegedSkill{{Name: "new", ResourceID: "skill_new", ContentHash: tree.ContentHash}}, TargetID: SystemTargetID, ApplyID: "apply_test", Operations: []PrivilegedOperation{{Source: source, Destination: roots.Native, Archive: filepath.Join(roots.Archives, "apply_test", SystemTargetID, "entries", "0000"), ExpectedFingerprint: fp, ExpectedSecurityFingerprint: security, SourceFingerprint: sfp}}}
}

// Break: path or identity validation lets a privileged mutation escape its declared roots.
func TestPrivilegedRequestRejectsRelativeAndOutOfRootPaths(t *testing.T) {
	for _, kind := range []string{"relative", "dirty", "outside", "source-outside", "archive-outside", "duplicate", "target-id", "apply-id", "source-missing", "source-symlink", "parent-symlink", "stale", "source-stale"} {
		t.Run(kind, func(t *testing.T) {
			roots, r := privilegedFixture(t)
			switch kind {
			case "relative":
				r.Operations[0].Destination = "relative"
			case "dirty":
				r.Operations[0].Destination = roots.Native + "/../skills"
			case "outside":
				r.Operations[0].Destination = filepath.Join(filepath.Dir(roots.Native), "other")
			case "source-outside":
				r.Operations[0].Source = roots.Native
			case "archive-outside":
				r.Operations[0].Archive = filepath.Join(roots.Archives, "other")
			case "duplicate":
				r.Operations = append(r.Operations, r.Operations[0])
			case "target-id":
				r.TargetID = "target_other"
			case "apply-id":
				r.ApplyID = "apply_other"
			case "source-missing":
				os.RemoveAll(r.Operations[0].Source)
			case "source-symlink":
				os.RemoveAll(r.Operations[0].Source)
				if err := os.Symlink(roots.Native, r.Operations[0].Source); err != nil {
					t.Fatal(err)
				}
			case "parent-symlink":
				parent := filepath.Dir(r.Operations[0].Source)
				moved := parent + "-moved"
				if err := os.Rename(parent, moved); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(moved, parent); err != nil {
					t.Fatal(err)
				}
			case "stale":
				artifactWrite(t, roots.Native, "external", "external", 0600)
			case "source-stale":
				artifactWrite(t, r.Operations[0].Source, "external", "external", 0600)
			}
			before := filesystemSnapshot(t, roots.Native)
			if err := applyPrivilegedRequest(context.Background(), roots, r); err == nil {
				t.Fatal("unsafe request accepted")
			}
			if !reflect.DeepEqual(before, filesystemSnapshot(t, roots.Native)) {
				t.Fatal("rejected request changed native state")
			}
		})
	}
}

// Break: the helper decodes unknown command fields or accepts trailing/duplicate JSON.
func TestPrivilegedRequestContainsNoShellCommand(t *testing.T) {
	_, r := privilegedFixture(t)
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "command") {
		t.Fatal("request contains command")
	}
	for _, input := range []string{`{"targetId":"target_system","applyId":"apply_x","operations":[],"command":"touch /etc/unsafe"}`, string(raw) + " {}", strings.Replace(string(raw), `"targetId":`, `"targetId":"target_other","targetId":`, 1), strings.Replace(string(raw), `"targetId":`, `"TARGETID":"target_other","targetId":`, 1)} {
		var decoded PrivilegedRequest
		if err := strictPrivilegedJSON([]byte(input), &decoded); err == nil {
			t.Fatalf("unsafe JSON accepted: %s", input)
		}
	}
}

func TestPrivilegedConsumptionNeverReplacesExistingRecord(t *testing.T) {
	roots, _ := privilegedFixture(t)
	root, err := privateRequestRoot(roots.Requests, true)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := writePrivateFile(root, "request.json", []byte("new")); err != nil {
		t.Fatal(err)
	}
	if err := writePrivateFile(root, "request.json.consumed", []byte("previous")); err != nil {
		t.Fatal(err)
	}
	if err := consumePrivateRequest(root, "request.json"); err == nil {
		t.Fatal("existing consumption record replaced")
	}
	for name, want := range map[string]string{"request.json": "new", "request.json.consumed": "previous"} {
		if data, err := readPrivateFile(root, name); err != nil || string(data) != want {
			t.Fatalf("%s = %q, %v", name, data, err)
		}
	}
}

// Break: the helper publishes undeclared paths, loses modes, or fails to archive original bytes.
func TestSystemHelperAppliesOnlyDeclaredArchiveSwap(t *testing.T) {
	roots, r := privilegedFixture(t)
	sibling := filepath.Join(filepath.Dir(roots.Native), "unrelated")
	if err := os.WriteFile(sibling, []byte("untouched"), 0600); err != nil {
		t.Fatal(err)
	}
	before := filesystemSnapshot(t, roots.Native)
	if err := applyPrivilegedRequest(context.Background(), roots, r); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(roots.Native, "new/SKILL.md")); err != nil || string(b) != privilegedSkillMarkdown {
		t.Fatalf("publication %q %v", b, err)
	}
	if !reflect.DeepEqual(before, filesystemSnapshot(t, r.Operations[0].Archive)) {
		t.Fatal("archive lost original tree")
	}
	if b, _ := os.ReadFile(sibling); string(b) != "untouched" {
		t.Fatal("undeclared sibling changed")
	}
	if _, err := os.Lstat(r.Operations[0].Source); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("staged source not consumed")
	}
}

// Break: rollback bypasses authorization, consumes the chosen archive, or loses safety history.
func TestSystemRollbackUsesAuthorization(t *testing.T) {
	s, target, roots := systemFixture(t)
	original := filesystemSnapshot(t, target.Path)
	s.privilegedWriter = privilegedWriterFunc(func(ctx context.Context, r PrivilegedRequest) error { return applyPrivilegedRequest(ctx, roots, r) })
	applied := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, target.ID)})[0]
	if applied.Status != TargetApplySuccess {
		t.Fatalf("apply = %+v", applied)
	}
	published := filesystemSnapshot(t, target.Path)
	before, _ := s.TargetHistory(context.Background(), target.ID)
	archives := filesystemSnapshot(t, s.store.paths.Archives)
	s.privilegedWriter = privilegedWriterFunc(func(context.Context, PrivilegedRequest) error { return newError(ErrAuthorizationDenied, "denied", "") })
	denied := s.RollbackTarget(context.Background(), RollbackTargetRequest{TargetID: target.ID, ApplyID: applied.ApplyID})
	after, _ := s.TargetHistory(context.Background(), target.ID)
	if denied.Status != TargetApplyBlocked || len(denied.Issues) != 1 || denied.Issues[0].Code != ErrAuthorizationDenied || !reflect.DeepEqual(before, after) || !reflect.DeepEqual(published, filesystemSnapshot(t, target.Path)) || !reflect.DeepEqual(archives, filesystemSnapshot(t, s.store.paths.Archives)) {
		t.Fatalf("denied rollback changed state: %+v", denied)
	}
	s.privilegedWriter = privilegedWriterFunc(func(ctx context.Context, r PrivilegedRequest) error { return applyPrivilegedRequest(ctx, roots, r) })
	restored := s.RollbackTarget(context.Background(), RollbackTargetRequest{TargetID: target.ID, ApplyID: applied.ApplyID})
	if restored.Status != TargetApplyRolledBack || !restored.RolledBack || restored.Archive == "" || !reflect.DeepEqual(original, filesystemSnapshot(t, target.Path)) {
		t.Fatalf("rollback = %+v", restored)
	}
	if _, err := readArchive(s.store.paths, applied.ApplyID, target.ID); err != nil {
		t.Fatalf("chosen archive consumed: %v", err)
	}
}

// Break: Windows argv escaping turns spaces, quotes, or trailing slashes into
// additional parameters. Literals are derived from the documented CRT grammar.
func TestPrivilegedWindowsArgvEncoder(t *testing.T) {
	for _, tt := range []struct {
		args []string
		want string
	}{
		{[]string{""}, `""`},
		{[]string{"system-helper", "--request", `C:\Rootyard files\request.json`}, `"system-helper" "--request" "C:\Rootyard files\request.json"`},
		{[]string{`a"b`, `C:\trailing\`}, `"a\"b" "C:\trailing\\"`},
		{[]string{`x\"y`, "one\ttwo", "$(no shell) & |"}, `"x\\\"y" "one` + "\t" + `two" "$(no shell) & |"`},
	} {
		if got := encodeWindowsArgv(tt.args); got != tt.want {
			t.Fatalf("argv %q: got %q want %q", tt.args, got, tt.want)
		}
	}
}

// Break: a helper cancellation between declared operations leaves a partial
// native swap, instead of returning the original tree and staged input.
func TestSystemHelperCompensatesCancelledPublication(t *testing.T) {
	roots, r := privilegedFixture(t)
	manifest := filepath.Join(filepath.Dir(r.Operations[0].Source), "manifest.json")
	if err := os.WriteFile(manifest, []byte(`{}`), 0600); err != nil {
		t.Fatal(err)
	}
	fp, _ := privilegedFingerprint(context.Background(), manifest)
	r.Operations = append(r.Operations, PrivilegedOperation{Source: manifest, SourceFingerprint: fp, Destination: filepath.Join(roots.Archives, r.ApplyID, r.TargetID, "manifest.json"), ExpectedFingerprint: "missing"})
	native := filesystemSnapshot(t, roots.Native)
	staged := filesystemSnapshot(t, r.Operations[0].Source)
	ctx := cancelWhenArchived{Context: context.Background(), archive: r.Operations[0].Archive}
	if err := applyPrivilegedRequest(ctx, roots, r); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation = %v", err)
	}
	if !reflect.DeepEqual(native, filesystemSnapshot(t, roots.Native)) || !reflect.DeepEqual(staged, filesystemSnapshot(t, r.Operations[0].Source)) {
		t.Fatal("compensation lost native or staged input")
	}
}

type cancelWhenArchived struct {
	context.Context
	archive string
}

func (c cancelWhenArchived) Err() error {
	if _, err := os.Lstat(c.archive); err == nil {
		return context.Canceled
	}
	return nil
}

// Break: helper request/result files are public, replayable, or not nonce-bound.
func TestPrivilegedProtocolIsPrivateNonceBoundAndSingleUse(t *testing.T) {
	roots, r := privilegedFixture(t)
	writer := &nativePrivilegedWriter{roots: roots}
	var consumedPath, nonce string
	writer.launch = func(ctx context.Context, executable string, args []string) error {
		if !filepath.IsAbs(executable) || len(args) != 5 || args[0] != "system-helper" || args[1] != "--request" || args[3] != "--nonce" {
			t.Fatalf("unsafe argv: %q %q", executable, args)
		}
		consumedPath, nonce = args[2], args[4]
		for _, path := range []string{consumedPath, filepath.Join(roots.Requests, nonce+".result.json")} {
			info, err := os.Stat(path)
			if err != nil || info.Mode().Perm() != 0600 {
				t.Fatalf("permissions %s: %v %v", path, info, err)
			}
		}
		if err := runSystemHelper(ctx, roots, consumedPath, strings.Repeat("0", 64)); err == nil {
			t.Fatal("wrong nonce accepted")
		}
		if err := runSystemHelper(ctx, roots, consumedPath, nonce); err != nil {
			return err
		}
		if err := runSystemHelper(ctx, roots, consumedPath, nonce); err == nil {
			t.Fatal("request replay accepted")
		}
		return nil
	}
	if err := writer.Apply(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	if files, err := os.ReadDir(roots.Requests); err != nil || len(files) != 0 {
		t.Fatalf("request cleanup: %v %v", files, err)
	}
}

// Break: a forged helper result is accepted for a different nonce/transaction.
func TestPrivilegedWriterRejectsForgedResult(t *testing.T) {
	roots, r := privilegedFixture(t)
	writer := &nativePrivilegedWriter{roots: roots, launch: func(_ context.Context, _ string, args []string) error {
		result := privilegedResult{Nonce: strings.Repeat("f", 64), TargetID: r.TargetID, ApplyID: r.ApplyID}
		b, _ := json.Marshal(result)
		return os.WriteFile(filepath.Join(roots.Requests, args[4]+".result.json"), b, 0600)
	}}
	before := filesystemSnapshot(t, roots.Native)
	if err := writer.Apply(context.Background(), r); err == nil {
		t.Fatal("forged result accepted")
	}
	if !reflect.DeepEqual(before, filesystemSnapshot(t, roots.Native)) {
		t.Fatal("forged result changed native state")
	}
}

// Break: a helper result hardlink redirects an elevated write to another file.
func TestPrivilegedHelperRejectsHardlinkedResult(t *testing.T) {
	roots, r := privilegedFixture(t)
	writer := &nativePrivilegedWriter{roots: roots, launch: func(ctx context.Context, _ string, args []string) error {
		result := filepath.Join(roots.Requests, args[4]+".result.json")
		outside := filepath.Join(filepath.Dir(roots.Requests), "unrelated")
		if err := os.WriteFile(outside, []byte("untouched"), 0600); err != nil {
			return err
		}
		if err := os.Remove(result); err != nil {
			return err
		}
		if err := os.Link(outside, result); err != nil {
			return err
		}
		err := runSystemHelper(ctx, roots, args[2], args[4])
		if b, _ := os.ReadFile(outside); string(b) != "untouched" {
			t.Fatal("helper overwrote hardlink target")
		}
		return err
	}}
	if err := writer.Apply(context.Background(), r); err == nil {
		t.Fatal("hardlinked result accepted")
	}
}

// Break: system history persistence failure leaves native publication applied.
func TestSystemHistoryFailureCompensates(t *testing.T) {
	s, target, roots := systemFixture(t)
	original := filesystemSnapshot(t, target.Path)
	s.privilegedWriter = privilegedWriterFunc(func(ctx context.Context, r PrivilegedRequest) error { return applyPrivilegedRequest(ctx, roots, r) })
	if err := os.Mkdir(s.store.paths.State, 0700); err != nil {
		t.Fatal(err)
	}
	result := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, target.ID)})[0]
	if result.Status != TargetApplyFailed || !result.RolledBack || !reflect.DeepEqual(original, filesystemSnapshot(t, target.Path)) {
		t.Fatalf("history failure = %+v", result)
	}
}

// Break: restoring an absent system scope leaves its newly created parent.
func TestSystemRollbackRestoresAbsentNativeParent(t *testing.T) {
	s, doc, _, _ := targetPlanFixture(t, false)
	doc, err := s.UpdateTarget(context.Background(), UpdateTargetRequest{Revision: doc.Revision, ID: SystemTargetID, PresetID: stringPointer("preset")})
	if err != nil {
		t.Fatal(err)
	}
	target := doc.Config.Targets[1]
	roots := privilegedRootsFor(s.store.paths, target.Path)
	s.privilegedWriter = privilegedWriterFunc(func(ctx context.Context, r PrivilegedRequest) error { return applyPrivilegedRequest(ctx, roots, r) })
	applied := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, target.ID)})[0]
	if applied.Status != TargetApplySuccess {
		t.Fatalf("apply = %+v", applied)
	}
	rollback := s.RollbackTarget(context.Background(), RollbackTargetRequest{TargetID: target.ID, ApplyID: applied.ApplyID})
	if rollback.Status != TargetApplyRolledBack {
		t.Fatalf("rollback = %+v", rollback)
	}
	if _, err := os.Lstat(filepath.Dir(target.Path)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("new native parent survived rollback: %v", err)
	}
}

// Break: compensation erases an outside edit made after native publication.
func TestSystemHelperCompensationPreservesExternalEdit(t *testing.T) {
	roots, r := privilegedFixture(t)
	path := filepath.Join(filepath.Dir(r.Operations[0].Source), "manifest.json")
	if err := os.WriteFile(path, []byte(`{}`), 0600); err != nil {
		t.Fatal(err)
	}
	fp, _ := privilegedFingerprint(context.Background(), path)
	r.Operations = append(r.Operations, PrivilegedOperation{Source: path, SourceFingerprint: fp, Destination: filepath.Join(roots.Archives, r.ApplyID, r.TargetID, "manifest.json"), ExpectedFingerprint: "missing"})
	ctx := &editThenCancel{Context: context.Background(), destination: roots.Native}
	if err := applyPrivilegedRequest(ctx, roots, r); err == nil {
		t.Fatal("external mutation was accepted")
	}
	if b, err := os.ReadFile(filepath.Join(roots.Native, "external")); err != nil || string(b) != "outside" {
		t.Fatalf("outside edit lost: %q %v", b, err)
	}
	if b, err := os.ReadFile(filepath.Join(r.Operations[0].Archive, "old/SKILL.md")); err != nil || string(b) != "old" {
		t.Fatalf("recovery archive lost: %q %v", b, err)
	}
}

type editThenCancel struct {
	context.Context
	destination string
	edited      bool
}

func (c *editThenCancel) Err() error {
	if _, err := os.Lstat(filepath.Join(c.destination, "new/SKILL.md")); err == nil && !c.edited {
		c.edited = true
		_ = os.WriteFile(filepath.Join(c.destination, "external"), []byte("outside"), 0600)
	}
	if c.edited {
		return context.Canceled
	}
	return nil
}

// Break: restoring an absent native root creates a parent that was also absent.
func TestSystemHelperAbsentRestoreDoesNotCreateParents(t *testing.T) {
	roots, r := privilegedFixture(t)
	if err := os.RemoveAll(filepath.Dir(roots.Native)); err != nil {
		t.Fatal(err)
	}
	r.Operations[0].Source = ""
	r.Skills = nil
	r.Operations[0].SourceFingerprint = "missing"
	r.Operations[0].ExpectedFingerprint = "missing"
	r.Operations[0].ExpectedSecurityFingerprint = "missing"
	if err := applyPrivilegedRequest(context.Background(), roots, r); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Dir(roots.Native)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("absent restore created parents: %v", err)
	}
}
