package projectenv

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

const ErrAuthorizationDenied ErrorCode = "authorization_denied"

// Only explicit filesystem operations cross the authorization boundary. Source
// is empty solely when restoring an originally absent native root.
type PrivilegedOperation struct {
	Source                      string `json:"source"`
	Destination                 string `json:"destination"`
	Archive                     string `json:"archive"`
	ExpectedFingerprint         string `json:"expectedFingerprint"`
	ExpectedSecurityFingerprint string `json:"expectedSecurityFingerprint,omitempty"`
	SourceFingerprint           string `json:"sourceFingerprint"`
	RestoreSource               string `json:"restoreSource,omitempty"`
}
type PrivilegedRequest struct {
	TargetID   string                `json:"targetId"`
	ApplyID    string                `json:"applyId"`
	Skills     []PrivilegedSkill     `json:"skills"`
	Operations []PrivilegedOperation `json:"operations"`
}

// Names select only direct children of the fixed native root. Content hashes
// bind the complete canonical Skill payload; no extra privileged paths follow.
type PrivilegedSkill struct {
	Name        string `json:"name"`
	ResourceID  string `json:"resourceId"`
	ContentHash string `json:"contentHash"`
}
type PrivilegedWriter interface {
	Apply(context.Context, PrivilegedRequest) error
}

type privilegedRoots struct{ Native, Staging, Archives, Requests, Git, Codex string }

func privilegedRootsFor(paths Paths, native string) privilegedRoots {
	// Trust the platform-owned /etc alias only, never caller-controlled suffixes.
	if runtime.GOOS == "darwin" && PathContains("/etc", native) {
		if prefix, err := filepath.EvalSymlinks("/etc"); err == nil {
			rel, _ := filepath.Rel("/etc", native)
			native = filepath.Join(prefix, rel)
		}
	}
	return privilegedRoots{Native: native, Staging: filepath.Join(paths.Resources, "staging"), Archives: paths.Archives, Requests: filepath.Join(paths.Resources, "requests")}
}

// The helper derives native authority from the platform, not from JSON, HOME,
// or a user-editable document. Only the private request root selects storage.
func SystemHelperRoots(requestPath string) (privilegedRoots, error) {
	root := filepath.Dir(requestPath)
	if filepath.Base(root) != "requests" || filepath.Base(filepath.Dir(root)) != "environment-resources" {
		return privilegedRoots{}, fmt.Errorf("invalid Rootyard request root")
	}
	paths := PathsForConfig(filepath.Join(filepath.Dir(filepath.Dir(root)), "config.json"))
	native, err := nativeSystemSkillsPath()
	if err != nil {
		return privilegedRoots{}, err
	}
	roots := privilegedRootsFor(paths, native)
	roots.Git, roots.Codex, err = nativeSystemSettingsPaths()
	roots.Git = canonicalSystemAlias(roots.Git)
	roots.Codex = canonicalSystemAlias(roots.Codex)
	return roots, err
}

func privilegedPath(path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || strings.ContainsRune(path, 0) {
		return fmt.Errorf("path must be absolute and clean: %s", path)
	}
	if runtime.GOOS == "windows" && (strings.HasPrefix(path, `\\`) || strings.Contains(strings.TrimPrefix(path, filepath.VolumeName(path)), ":")) {
		return fmt.Errorf("unsupported Windows path")
	}
	dir := filepath.Dir(path)
	for {
		held, err := openTransactionDir(dir, false)
		if err == nil {
			return held.Close()
		}
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return err
		}
		dir = parent
	}
}

// Raw tree fingerprints include modes, bytes, and link text without following
// links. Recovery does not depend on semantic parsing of native configuration.
func privilegedFingerprint(ctx context.Context, path string) (string, error) {
	if err := privilegedPath(path); err != nil {
		return "", err
	}
	parent, err := openTransactionDir(filepath.Dir(path), false)
	if errors.Is(err, os.ErrNotExist) {
		return "missing", nil
	}
	if err != nil {
		return "", err
	}
	defer parent.Close()
	return transactionEntryFingerprint(ctx, parent, filepath.Base(path))
}

func transactionEntryFingerprint(ctx context.Context, parent *os.File, name string) (string, error) {
	h := sha256.New()
	var walk func(*os.File, string, string) error
	walk = func(dir *os.File, name, relative string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		info, err := transactionInfo(dir, name)
		if err != nil {
			return err
		}
		fingerprintPart(h, []any{relative, uint32(info.Mode())})
		if info.Mode()&os.ModeSymlink != 0 {
			raw, err := transactionReadlink(dir, name)
			if err == nil {
				fingerprintPart(h, raw)
			}
			return err
		}
		if !info.IsDir() && !info.Mode().IsRegular() {
			return fmt.Errorf("unsupported transaction source type")
		}
		file, err := openSkillChild(dir, name, info.IsDir())
		if err != nil {
			return err
		}
		defer file.Close()
		current, err := file.Stat()
		if err != nil {
			return err
		}
		if !os.SameFile(info, current) || info.Mode() != current.Mode() {
			return fmt.Errorf("entry changed while fingerprinting")
		}
		if info.IsDir() {
			children, err := file.ReadDir(-1)
			if err != nil {
				return err
			}
			sort.Slice(children, func(i, j int) bool { return children[i].Name() < children[j].Name() })
			for _, child := range children {
				if err := walk(file, child.Name(), filepath.Join(relative, child.Name())); err != nil {
					return err
				}
			}
			return nil
		}
		content := sha256.New()
		if _, err := io.Copy(content, file); err != nil {
			return err
		}
		fingerprintPart(h, hex.EncodeToString(content.Sum(nil)))
		return nil
	}
	if err := walk(parent, name, "."); errors.Is(err, os.ErrNotExist) {
		return "missing", nil
	} else if err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func validatePrivilegedRequest(ctx context.Context, roots privilegedRoots, r PrivilegedRequest) error {
	for _, op := range r.Operations {
		if roots.nativeFile(op.Destination) {
			return validatePrivilegedSettingsRequest(ctx, roots, r)
		}
	}
	return validatePrivilegedSkillsRequest(ctx, roots, r)
}
func validatePrivilegedSkillsRequest(ctx context.Context, roots privilegedRoots, r PrivilegedRequest) error {
	if r.TargetID != SystemTargetID || !strings.HasPrefix(r.ApplyID, "apply_") || len(r.ApplyID) <= 6 || !archiveLeaf(r.ApplyID) || len(r.Operations) == 0 || len(r.Operations) > 3 {
		return fmt.Errorf("invalid privileged transaction identity")
	}
	for _, root := range []string{roots.Native, roots.Staging, roots.Archives, roots.Requests} {
		if err := privilegedPath(root); err != nil {
			return err
		}
	}
	stage := filepath.Join(roots.Staging, r.ApplyID, r.TargetID)
	archive := filepath.Join(roots.Archives, r.ApplyID, r.TargetID)
	seen := map[string]bool{}
	for i, op := range r.Operations {
		if err := privilegedPath(op.Destination); err != nil {
			return err
		}
		if seen[normalizePath(op.Destination)] {
			return fmt.Errorf("duplicate destination")
		}
		seen[normalizePath(op.Destination)] = true
		native := op.Destination == roots.Native
		parentArchive := op.Destination == filepath.Dir(roots.Native) && i == 1 && op.Source == "" && op.Archive == filepath.Join(archive, "entries", "0001")
		if native {
			if i != 0 || op.Archive != filepath.Join(archive, "entries", "0000") {
				return fmt.Errorf("invalid native archive destination")
			}
		} else if parentArchive {
			if r.Operations[0].Source != "" {
				return fmt.Errorf("parent archival requires absent native restoration")
			}
		} else if i != len(r.Operations)-1 || op.Destination != filepath.Join(archive, "manifest.json") || op.Archive != "" || op.Source != filepath.Join(stage, "manifest.json") {
			return fmt.Errorf("destination is not allowlisted")
		}
		if op.Archive != "" {
			if err := privilegedPath(op.Archive); err != nil {
				return err
			}
			fp, err := privilegedFingerprint(ctx, op.Archive)
			if err != nil {
				return err
			}
			if fp != "missing" {
				return fmt.Errorf("archive already exists")
			}
		}
		if op.Source != "" {
			expected := filepath.Join(stage, "native")
			if native && op.RestoreSource != "" {
				expected = op.RestoreSource
			}
			if !native {
				expected = filepath.Join(stage, "manifest.json")
			}
			if op.Source != expected {
				return fmt.Errorf("source is not allowlisted")
			}
			if err := privilegedPath(op.Source); err != nil {
				return err
			}
			info, err := os.Lstat(op.Source)
			if err != nil {
				return err
			}
			if info.Mode()&os.ModeSymlink != 0 || (native && !info.IsDir()) || (!native && !info.Mode().IsRegular()) {
				return fmt.Errorf("invalid staged source type")
			}
			fp, err := privilegedFingerprint(ctx, op.Source)
			if err != nil {
				return err
			}
			if fp == "missing" || fp != op.SourceFingerprint {
				return newError(ErrStalePlan, "staged source changed", op.Source)
			}
		} else if (!native && !parentArchive) || op.SourceFingerprint != "missing" {
			return fmt.Errorf("invalid absent source")
		}
		if op.RestoreSource != "" {
			if !native || op.Source == "" {
				return fmt.Errorf("read-access restoration requires a native source")
			}
			if err := privilegedPath(op.RestoreSource); err != nil {
				return err
			}
			rel, err := filepath.Rel(roots.Archives, op.RestoreSource)
			parts := strings.Split(filepath.ToSlash(rel), "/")
			if err != nil || len(parts) != 4 || !strings.HasPrefix(parts[0], "apply_") || !archiveLeaf(parts[0]) || parts[0] == r.ApplyID || parts[1] != r.TargetID || parts[2] != "entries" || parts[3] != "0000" {
				return fmt.Errorf("read-access archive is not allowlisted")
			}
			if fp, err := privilegedFingerprint(ctx, op.RestoreSource); err != nil || fp != op.SourceFingerprint {
				return errors.Join(err, newError(ErrStalePlan, "read-access archive differs from staged restoration", op.RestoreSource))
			}
		}
		if native {
			if err := validatePrivilegedNativeSource(ctx, op.Source, r.Skills, op.RestoreSource != ""); err != nil {
				return err
			}
			if fp, err := systemSecurityFingerprint(ctx, roots.Native); err != nil || op.ExpectedSecurityFingerprint == "" || fp != op.ExpectedSecurityFingerprint {
				return errors.Join(err, newError(ErrStalePlan, "native security policy changed", roots.Native))
			}
		} else if op.ExpectedSecurityFingerprint != "" {
			return fmt.Errorf("security guard is only valid for the native root")
		}
		fp, err := privilegedFingerprint(ctx, op.Destination)
		if err != nil {
			return err
		}
		if op.ExpectedFingerprint == "" || fp != op.ExpectedFingerprint {
			return newError(ErrStalePlan, "native destination changed", op.Destination)
		}
	}
	return nil
}

// Creates only necessary declared destination parents and tracks them for
// reverse-order rmdir compensation. Never recursively removes native data.
func privilegedParents(path string, created *[]string, mode os.FileMode, afterCreate ...func(string) error) error {
	missing := []string{}
	for dir := filepath.Dir(path); ; dir = filepath.Dir(dir) {
		held, err := openTransactionDir(dir, false)
		if err == nil {
			held.Close()
			break
		}
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		missing = append(missing, dir)
	}
	for i := len(missing) - 1; i >= 0; i-- {
		dir := missing[i]
		parent, err := openTransactionDir(filepath.Dir(dir), false)
		if err != nil {
			return err
		}
		if mode == 0755 {
			err = makePrivilegedDirectory(parent, filepath.Base(dir), true, func() error {
				*created = append(*created, dir)
				if len(afterCreate) > 0 {
					return afterCreate[0](dir)
				}
				return nil
			})
		} else {
			err = transactionMkdir(parent, filepath.Base(dir), mode)
		}
		if err == nil {
			if mode != 0755 {
				*created = append(*created, dir)
			}
			var child *os.File
			child, err = openSkillChild(parent, filepath.Base(dir), true)
			if err == nil {
				err = transactionChmodDirectory(child, mode)
				child.Close()
			}
			if err == nil {
				err = syncTransactionDir(parent)
			}
		}
		parent.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func privilegedRename(source, destination string, published func()) error {
	from, err := openTransactionDir(filepath.Dir(source), false)
	if err != nil {
		return err
	}
	defer from.Close()
	to, err := openTransactionDir(filepath.Dir(destination), false)
	if err != nil {
		return err
	}
	defer to.Close()
	if _, err := transactionInfo(to, filepath.Base(destination)); !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("rename destination is not absent: %s", destination)
	}
	if err := transactionRenameBetween(from, filepath.Base(source), to, filepath.Base(destination)); err != nil {
		return err
	}
	if published != nil {
		published()
	}
	return errors.Join(syncTransactionDir(from), syncTransactionDir(to))
}

func applyPrivilegedRequest(ctx context.Context, roots privilegedRoots, r PrivilegedRequest) error {
	return (&privilegedTransaction{roots: roots, request: r}).apply(ctx, nil)
}

// encoding/json rejects unknown fields but not duplicate keys. Reject both and
// trailing values before decoding any request/result into a typed value.
func strictPrivilegedJSON(data []byte, out any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	var value func() error
	value = func() error {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		delim, ok := token.(json.Delim)
		if !ok {
			return nil
		}
		switch delim {
		case '{':
			seen := map[string]bool{}
			for decoder.More() {
				key, err := decoder.Token()
				if err != nil {
					return err
				}
				name, ok := key.(string)
				// encoding/json also matches tagged fields case-insensitively.
				identity := strings.ToLower(name)
				if !ok || seen[identity] {
					return fmt.Errorf("duplicate JSON field")
				}
				seen[identity] = true
				if err := value(); err != nil {
					return err
				}
			}
		case '[':
			for decoder.More() {
				if err := value(); err != nil {
					return err
				}
			}
		default:
			return fmt.Errorf("invalid JSON delimiter")
		}
		_, err = decoder.Token()
		return err
	}
	if err := value(); err != nil {
		return err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return fmt.Errorf("trailing JSON")
	}
	decoder = json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	return decoder.Decode(out)
}

type privilegedEnvelope struct {
	Nonce   string            `json:"nonce"`
	Request PrivilegedRequest `json:"request"`
}
type privilegedResult struct {
	Nonce    string            `json:"nonce"`
	TargetID string            `json:"targetId"`
	ApplyID  string            `json:"applyId"`
	Code     ErrorCode         `json:"code"`
	Message  string            `json:"message"`
	Outcome  privilegedOutcome `json:"outcome"`
}
type nativePrivilegedWriter struct {
	roots   privilegedRoots
	launch  func(context.Context, string, []string) error
	initErr error
}

func NewPrivilegedWriter(configPath string) PrivilegedWriter {
	paths := PathsForConfig(configPath)
	if abs, err := filepath.Abs(paths.Resources); err == nil {
		paths.Resources = abs
		paths.Archives = filepath.Join(abs, "archives")
	}
	native, err := nativeSystemSkillsPath()
	roots := privilegedRootsFor(paths, native)
	if err == nil {
		roots.Git, roots.Codex, err = nativeSystemSettingsPaths()
		roots.Git = canonicalSystemAlias(roots.Git)
		roots.Codex = canonicalSystemAlias(roots.Codex)
	}
	return &nativePrivilegedWriter{roots: roots, launch: launchPrivilegedHelper, initErr: err}
}
func (s *Service) SetPrivilegedWriter(writer PrivilegedWriter) { s.privilegedWriter = writer }

func privateRequestRoot(root string, create bool) (*os.File, error) {
	dir, err := openTransactionDir(root, create)
	if err != nil {
		return nil, err
	}
	if create {
		err = securePrivateDirectory(dir)
	}
	if err == nil {
		err = validatePrivateDirectory(dir)
	}
	if err != nil {
		dir.Close()
		return nil, err
	}
	return dir, nil
}
func writePrivateFile(dir *os.File, name string, data []byte) error {
	file, err := transactionCreate(dir, name, 0600)
	if err != nil {
		return err
	}
	defer file.Close()
	if _, err = file.Write(data); err == nil {
		err = file.Sync()
	}
	return err
}
func readPrivateFile(root *os.File, name string) ([]byte, error) {
	file, err := openSkillChild(root, name, false)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("request/result must be a regular file")
	}
	if err := validatePrivateFile(root, file); err != nil {
		return nil, err
	}
	b, err := io.ReadAll(io.LimitReader(file, 1<<20+1))
	if len(b) > 1<<20 {
		return nil, fmt.Errorf("request too large")
	}
	return b, err
}
func validNonce(nonce string) bool {
	b, err := hex.DecodeString(nonce)
	return err == nil && len(b) == 32 && hex.EncodeToString(b) == nonce
}

func consumePrivateRequest(root *os.File, name string) error {
	if err := transactionRenameBetween(root, name, root, name+".consumed"); err != nil {
		return err
	}
	return syncTransactionDir(root)
}

func (w *nativePrivilegedWriter) Apply(ctx context.Context, r PrivilegedRequest) (err error) {
	launched := false
	defer func() {
		if err != nil && !launched {
			err = &privilegedFailure{Err: err}
		}
	}()
	if w.initErr != nil {
		return w.initErr
	}
	if err := validatePrivilegedRequest(ctx, w.roots, r); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	root, err := privateRequestRoot(w.roots.Requests, true)
	if err != nil {
		return err
	}
	defer root.Close()
	nonceBytes := make([]byte, 32)
	if _, err := rand.Read(nonceBytes); err != nil {
		return err
	}
	nonce := hex.EncodeToString(nonceBytes)
	name := nonce + ".json"
	resultName := nonce + ".result.json"
	cleanupProtocol := true
	defer func() {
		if cleanupProtocol {
			_ = transactionRemove(root, name, false)
			_ = transactionRemove(root, name+".consumed", false)
			_ = transactionRemove(root, resultName, false)
		}
	}()
	data, _ := json.Marshal(privilegedEnvelope{Nonce: nonce, Request: r})
	if err := writePrivateFile(root, name, data); err != nil {
		return err
	}
	if err := writePrivateFile(root, resultName, nil); err != nil {
		return err
	}
	if err := syncTransactionDir(root); err != nil {
		return err
	}
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	executable, err = filepath.EvalSymlinks(executable)
	if err != nil {
		return err
	}
	launched = true
	launchErr := w.launch(ctx, executable, []string{"system-helper", "--request", filepath.Join(w.roots.Requests, name), "--nonce", nonce})
	if IsCode(launchErr, ErrAuthorizationDenied) {
		return launchErr
	}
	uncertain := func(cause error) error {
		var failure *privilegedFailure
		if errors.As(launchErr, &failure) {
			cleanupProtocol = !failure.Outcome.PublicationStarted || failure.Outcome.CompensationComplete
			return failure
		}
		outcome := privilegedOutcome{PublicationStarted: true, RecoveryPath: filepath.Join(w.roots.Requests, name+".consumed")}
		if privilegedOriginalStateRestored(r) {
			outcome = privilegedOutcome{CompensationComplete: true}
		}
		cleanupProtocol = outcome.CompensationComplete
		return &privilegedFailure{Outcome: outcome, Err: errors.Join(launchErr, cause)}
	}
	data, err = readPrivateFile(root, resultName)
	if err != nil {
		return uncertain(err)
	}
	var result privilegedResult
	if err := strictPrivilegedJSON(data, &result); err != nil {
		return uncertain(err)
	}
	if result.Nonce != nonce || result.TargetID != r.TargetID || result.ApplyID != r.ApplyID {
		return uncertain(fmt.Errorf("helper result identity mismatch"))
	}
	if result.Code != "" {
		cleanupProtocol = !result.Outcome.PublicationStarted || result.Outcome.CompensationComplete
		return &privilegedFailure{Outcome: result.Outcome, Err: newError(result.Code, "system helper failed", result.Message)}
	}
	if launchErr != nil {
		return uncertain(launchErr)
	}
	return nil
}

// If delivery itself is unavailable, only a complete match of every original
// source/destination/archive can establish that cleanup is safe.
func privilegedOriginalStateRestored(request PrivilegedRequest) bool {
	for _, op := range request.Operations {
		if op.ExpectedSecurityFingerprint != "" {
			if fp, err := systemSecurityFingerprint(context.Background(), op.Destination); err != nil || fp != op.ExpectedSecurityFingerprint {
				return false
			}
		}
		for path, expected := range map[string]string{op.Source: op.SourceFingerprint, op.RestoreSource: op.SourceFingerprint, op.Destination: op.ExpectedFingerprint, op.Archive: "missing"} {
			if path == "" {
				continue
			}
			fp, err := privilegedFingerprint(context.Background(), path)
			if err != nil || fp != expected {
				return false
			}
		}
	}
	return true
}

// RunSystemHelper consumes the request atomically before mutation. A second
// invocation with the same path/nonce cannot replay it. Tests inject roots and
// never call this entry point with platform system paths.
func RunSystemHelper(ctx context.Context, requestPath, nonce string) error {
	if err := requirePrivilegedIdentity(); err != nil {
		return err
	}
	roots, err := SystemHelperRoots(requestPath)
	if err != nil {
		return err
	}
	return runSystemHelper(ctx, roots, requestPath, nonce)
}
func runSystemHelper(ctx context.Context, roots privilegedRoots, requestPath, nonce string, resultWriters ...func(*os.File, string, []byte) error) error {
	writeResult := rewritePrivateResult
	if len(resultWriters) > 0 {
		writeResult = resultWriters[0]
	}
	if !validNonce(nonce) || requestPath != filepath.Join(roots.Requests, nonce+".json") {
		return fmt.Errorf("invalid request identity")
	}
	if err := privilegedPath(requestPath); err != nil {
		return err
	}
	root, err := privateRequestRoot(roots.Requests, false)
	if err != nil {
		return err
	}
	defer root.Close()
	name := filepath.Base(requestPath)
	data, err := readPrivateFile(root, name)
	if err != nil {
		return err
	}
	var envelope privilegedEnvelope
	if err := strictPrivilegedJSON(data, &envelope); err != nil {
		return err
	}
	if envelope.Nonce != nonce {
		return fmt.Errorf("request nonce mismatch")
	}
	resultName := nonce + ".result.json"
	if _, err := readPrivateFile(root, resultName); err != nil {
		return err
	}
	if err := consumePrivateRequest(root, name); err != nil {
		return err
	}
	result := privilegedResult{Nonce: nonce, TargetID: envelope.Request.TargetID, ApplyID: envelope.Request.ApplyID}
	x := privilegedTransaction{roots: roots, request: envelope.Request}
	err = x.apply(ctx, func() error {
		result.Outcome = x.outcome
		data, _ := json.Marshal(result)
		return writeResult(root, resultName, data)
	})
	if err != nil {
		var failure *privilegedFailure
		if errors.As(err, &failure) {
			result.Outcome = failure.Outcome
		}
		result.Code = ErrApplyFailed
		result.Message = err.Error()
		var typed *Error
		if errors.As(err, &typed) {
			result.Code = typed.Code
		}
		data, _ = json.Marshal(result)
		if writeErr := writeResult(root, resultName, data); writeErr != nil {
			return errors.Join(err, writeErr)
		}
	}
	// A typed operation failure is carried by the nonce-bound result file.
	return nil
}
