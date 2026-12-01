package projectenv

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// NativeFileStateFingerprint identifies an absent or regular native file from
// its mode and exact bytes, independently of provider semantic fingerprints.
func NativeFileStateFingerprint(exists bool, mode os.FileMode, content []byte) string {
	h := nativeFileStateHash(exists, mode)
	_, _ = h.Write(content)
	return hex.EncodeToString(h.Sum(nil))
}

func nativeFileStateHash(exists bool, mode os.FileMode) hash.Hash {
	h := sha256.New()
	kind := "absent"
	if exists {
		kind = "regular"
	}
	_, _ = io.WriteString(h, "rootyard-native-file-v1\x00"+kind+"\x00")
	if exists {
		mode &= os.ModePerm | os.ModeSetuid | os.ModeSetgid | os.ModeSticky
		if runtime.GOOS == "windows" {
			// Windows chmod exposes only the read-only attribute. Normalize the
			// requested POSIX mode to that attribute, just as os.File.Chmod does.
			mode &= 0200
		}
		var encoded [4]byte
		binary.LittleEndian.PutUint32(encoded[:], uint32(mode))
		_, _ = h.Write(encoded[:])
	}
	return h
}

func nativeFileStateFingerprint(ctx context.Context, path string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	parent, err := openTransactionDir(filepath.Dir(path), false)
	if errors.Is(err, os.ErrNotExist) {
		return NativeFileStateFingerprint(false, 0, nil), nil
	}
	if err != nil {
		return "", err
	}
	defer parent.Close()
	fingerprint, _, err := nativeFileStateFingerprintAt(ctx, parent, filepath.Base(path))
	return fingerprint, err
}

func nativeFileStateFingerprintAt(ctx context.Context, parent *os.File, name string) (string, bool, error) {
	if err := ctx.Err(); err != nil {
		return "", false, err
	}
	info, err := transactionInfo(parent, name)
	if errors.Is(err, os.ErrNotExist) {
		return NativeFileStateFingerprint(false, 0, nil), false, nil
	}
	if err != nil {
		return "", false, err
	}
	if !info.Mode().IsRegular() {
		return "", false, fmt.Errorf("native configuration state is not a regular file: %s", name)
	}
	file, err := openSkillChild(parent, name, false)
	if err != nil {
		return "", false, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return "", false, err
	}
	if !sameNativeFileState(info, opened) {
		return "", false, fmt.Errorf("native configuration changed while opening: %s", name)
	}
	h := nativeFileStateHash(true, info.Mode())
	if _, err := io.Copy(h, file); err != nil {
		return "", false, err
	}
	current, err := transactionInfo(parent, name)
	if err != nil {
		return "", false, err
	}
	if !sameNativeFileState(info, current) {
		return "", false, fmt.Errorf("native configuration changed while reading: %s", name)
	}
	if err := ctx.Err(); err != nil {
		return "", false, err
	}
	return hex.EncodeToString(h.Sum(nil)), true, nil
}

func sameNativeFileState(left, right os.FileInfo) bool {
	return os.SameFile(left, right) && left.Mode() == right.Mode() && left.Size() == right.Size() && left.ModTime().Equal(right.ModTime())
}

// Derive guards from stored bytes for every archive version. Parent markers
// never stand in for the provider's actual native file.
func archivedNativeFileStateFingerprint(ctx context.Context, paths Paths, manifest ArchiveManifest, native Target) (string, error) {
	for _, entry := range manifest.Entries {
		if entry.Provider != native.Adapter || normalizePath(entry.NativePath) != normalizePath(native.ConfigPath) {
			continue
		}
		if !entry.Existed {
			return NativeFileStateFingerprint(false, 0, nil), nil
		}
		prefix := filepath.ToSlash(filepath.Join("archives", manifest.ApplyID, manifest.TargetID, "entries")) + "/"
		if !os.FileMode(entry.Mode).IsRegular() || entry.Symlink || !safeResourceRelativePath(entry.StoredPath) || !strings.HasPrefix(entry.StoredPath, prefix) || !archiveLeaf(strings.TrimPrefix(entry.StoredPath, prefix)) {
			return "", fmt.Errorf("invalid archived native configuration state")
		}
		parent, err := archiveRoot(paths, false)
		if err != nil {
			return "", err
		}
		parts := strings.Split(strings.TrimPrefix(entry.StoredPath, "archives/"), "/")
		for _, part := range parts[:len(parts)-1] {
			next, err := openSkillChild(parent, part, true)
			_ = parent.Close()
			if err != nil {
				return "", err
			}
			parent = next
		}
		fingerprint, exists, err := nativeFileStateFingerprintAt(ctx, parent, parts[len(parts)-1])
		_ = parent.Close()
		if err == nil && !exists {
			err = fmt.Errorf("archived native configuration is missing")
		}
		return fingerprint, err
	}
	return "", fmt.Errorf("native configuration entry is missing from archive: %s", native.Adapter)
}
