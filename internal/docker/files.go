package docker

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const MaxContainerFileBytes = 2 * 1024 * 1024
const maxContainerDirEntries = 10000

type FileEntry struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	IsDir     bool   `json:"isDir"`
	IsSymlink bool   `json:"isSymlink"`
	IsSpecial bool   `json:"isSpecial"`
	Size      int64  `json:"size"`
	ModTime   int64  `json:"modTime"`
}

type FileData struct {
	Data     []byte `json:"data"`
	Version  string `json:"version"`
	Size     int64  `json:"size"`
	ModTime  int64  `json:"modTime"`
	IsBinary bool   `json:"isBinary"`
	Mode     int64  `json:"mode"`
}

var containerFileID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)
var fileVersion = regexp.MustCompile(`^[a-f0-9]{64}$`)

func validateContainerPath(id, p string) (string, error) {
	if !containerFileID.MatchString(id) {
		return "", errors.New("invalid container identifier")
	}
	if !strings.HasPrefix(p, "/") || strings.ContainsRune(p, 0) || !utf8.ValidString(p) || len(p) > 4096 {
		return "", errors.New("container path must be an absolute POSIX path without NUL bytes")
	}
	for _, part := range strings.Split(p, "/") {
		if part == ".." {
			return "", errors.New("container path traversal is not allowed")
		}
	}
	return path.Clean(p), nil
}

// Static POSIX shell source; all user paths are positional arguments. GNU/BusyBox stat share
// the numeric format. NUL-separated fields preserve filenames containing tabs and newlines.
const listContainerFilesScript = `
set -eu
root=$1
[ -d "$root" ] || { printf '%s\n' 'not a readable directory' >&2; exit 1; }
command -v stat >/dev/null 2>&1 || { printf '%s\n' 'directory browsing requires stat' >&2; exit 1; }
[ -r "$root" ] && [ -x "$root" ] || { printf '%s\n' 'permission denied reading directory' >&2; exit 1; }
root=${root%/}
count=0
for item in "$root"/* "$root"/.[!.]* "$root"/..?*; do
  [ -e "$item" ] || [ -L "$item" ] || continue
  count=$((count + 1))
  [ "$count" -le 10000 ] || { printf '%s\n' 'directory_limit: more than 10000 entries' >&2; exit 1; }
  kind=special; link=0
  if [ -L "$item" ]; then kind=link; link=1
  elif [ -d "$item" ]; then kind=dir
  elif [ -f "$item" ]; then kind=file; fi
  meta=$(stat -c '%s %Y' -- "$item") || exit 1
  printf '%s\000%s\000%s\000%s\000%s\000' "$kind" "$link" "${meta% *}" "${meta##* }" "${item##*/}"
done
`

func (c *Client) ListFiles(ctx context.Context, id, dir string) ([]FileEntry, error) {
	p, err := validateContainerPath(id, dir)
	if err != nil {
		return nil, err
	}
	res := c.exec(ctx, c.Command(), "exec", id, "sh", "-c", listContainerFilesScript, "rootyard-files", p)
	if res.Err != nil {
		return nil, res.Err
	}
	if res.ExitCode != 0 {
		return nil, fileCommandError(res)
	}
	return parseContainerFiles(p, res.Stdout)
}

func fileCommandError(res execResult) error {
	if detail := strings.TrimSpace(res.Stderr); detail != "" {
		return errors.New(detail)
	}
	return fmt.Errorf("docker file operation exited with code %d", res.ExitCode)
}

func parseContainerFiles(dir, output string) ([]FileEntry, error) {
	entries := make([]FileEntry, 0)
	if output == "" {
		return entries, nil
	}
	if len(output) > 16*1024*1024 || !strings.HasSuffix(output, "\x00") {
		return nil, errors.New("invalid container directory listing")
	}
	fields := strings.Split(strings.TrimSuffix(output, "\x00"), "\x00")
	if len(fields)%5 != 0 {
		return nil, errors.New("invalid container directory listing")
	}
	if len(fields)/5 > maxContainerDirEntries {
		return nil, errors.New("directory_limit: more than 10000 entries")
	}
	for i := 0; i < len(fields); i += 5 {
		kind, name := fields[i], fields[i+4]
		size, err := strconv.ParseInt(fields[i+2], 10, 64)
		if err != nil || size < 0 {
			return nil, errors.New("invalid file size in container listing")
		}
		mtime, err := strconv.ParseInt(fields[i+3], 10, 64)
		if err != nil {
			return nil, errors.New("invalid file time in container listing")
		}
		if name == "" || name == "." || name == ".." || strings.Contains(name, "/") || !utf8.ValidString(name) {
			return nil, errors.New("invalid name in container listing")
		}
		if kind != "file" && kind != "dir" && kind != "link" && kind != "special" {
			return nil, errors.New("invalid file type in container listing")
		}
		entries = append(entries, FileEntry{Name: name, Path: path.Join(dir, name), IsDir: kind == "dir", IsSymlink: kind == "link", IsSpecial: kind == "special", Size: size, ModTime: mtime})
	}
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].IsDir != entries[j].IsDir {
			return entries[i].IsDir
		}
		return entries[i].Name < entries[j].Name
	})
	return entries, nil
}

type fileSnapshot struct {
	FileData
	header tar.Header
}

func (c *Client) readSnapshot(ctx context.Context, id, p string, maxBytes int) (fileSnapshot, error) {
	var result fileSnapshot
	clean, err := validateContainerPath(id, p)
	if err != nil {
		return result, err
	}
	if maxBytes <= 0 || maxBytes > MaxContainerFileBytes {
		maxBytes = MaxContainerFileBytes
	}
	err = c.consumeFile(ctx, id, clean, func(h *tar.Header, r io.Reader) error {
		if h.Size < 0 || h.Size > int64(maxBytes) {
			return fmt.Errorf("file_too_large: editor limit is %d bytes", maxBytes)
		}
		data, err := io.ReadAll(io.LimitReader(r, int64(maxBytes)+1))
		if err != nil {
			return err
		}
		if int64(len(data)) != h.Size {
			return io.ErrUnexpectedEOF
		}
		result.header = *h
		result.FileData = fileData(data, h)
		return nil
	})
	return result, err
}

func fileData(data []byte, h *tar.Header) FileData {
	sum := sha256.Sum256(data)
	return FileData{Data: data, Version: hex.EncodeToString(sum[:]), Size: int64(len(data)), ModTime: h.ModTime.UnixMilli(), IsBinary: bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data), Mode: h.Mode}
}

func (c *Client) ReadFile(ctx context.Context, id, p string, maxBytes int) (FileData, error) {
	snapshot, err := c.readSnapshot(ctx, id, p, maxBytes)
	return snapshot.FileData, err
}

func (c *Client) WriteFile(ctx context.Context, id, p string, data []byte, expectedVersion string) (FileData, error) {
	clean, err := validateContainerPath(id, p)
	if err != nil {
		return FileData{}, err
	}
	if !fileVersion.MatchString(expectedVersion) {
		return FileData{}, errors.New("a valid content version is required to save")
	}
	if len(data) > MaxContainerFileBytes {
		return FileData{}, errors.New("file_too_large: editor limit is 2097152 bytes")
	}
	current, err := c.readSnapshot(ctx, id, clean, MaxContainerFileBytes)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "could not find the file") {
			return FileData{}, fmt.Errorf("stale_version: current=missing: %w", err)
		}
		return FileData{}, fmt.Errorf("file changed or cannot be read before saving: %w", err)
	}
	if current.Version != expectedVersion {
		return FileData{}, fmt.Errorf("stale_version: current=%s", current.Version)
	}
	h := current.header
	h.Name = path.Base(clean)
	h.Size = int64(len(data))
	h.ModTime = time.Now()
	h.AccessTime = time.Time{}
	h.ChangeTime = time.Time{}
	h.PAXRecords = nil
	h.Xattrs = nil
	if err = c.sendFile(ctx, id, path.Dir(clean), &h, bytes.NewReader(data)); err != nil {
		return FileData{}, err
	}
	result := fileData(data, &h)
	result.Data = nil
	return result, nil
}

const checkUploadTargetScript = `set -eu
[ -d "$1" ] || { printf '%s\n' 'not a directory' >&2; exit 1; }
if [ -e "$2" ] || [ -L "$2" ]; then printf '%s\n' 'destination_exists: choose a different filename' >&2; exit 1; fi
`

func (c *Client) UploadFile(ctx context.Context, id, dir, localPath string) (string, error) {
	clean, err := validateContainerPath(id, dir)
	if err != nil {
		return "", err
	}
	source, err := os.Open(localPath)
	if err != nil {
		return "", err
	}
	defer source.Close()
	st, err := source.Stat()
	if err != nil {
		return "", err
	}
	if !st.Mode().IsRegular() {
		return "", errors.New("only a regular file can be uploaded")
	}
	name := filepath.Base(localPath)
	if name == "." || name == ".." || strings.ContainsAny(name, "/\x00") {
		return "", errors.New("invalid upload filename")
	}
	dest := path.Join(clean, name)
	res := c.exec(ctx, c.Command(), "exec", id, "sh", "-c", checkUploadTargetScript, "rootyard-upload", clean, dest)
	if res.Err != nil {
		return "", res.Err
	}
	if res.ExitCode != 0 {
		return "", fileCommandError(res)
	}
	h := &tar.Header{Name: name, Typeflag: tar.TypeReg, Size: st.Size(), Mode: int64(st.Mode().Perm()), ModTime: st.ModTime()}
	if err = c.sendFile(ctx, id, clean, h, source); err != nil {
		return "", err
	}
	return dest, nil
}

func (c *Client) DownloadFile(ctx context.Context, id, p, localPath string) error {
	clean, err := validateContainerPath(id, p)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(localPath), ".rootyard-download-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	err = c.consumeFile(ctx, id, clean, func(h *tar.Header, r io.Reader) error { _, err := io.Copy(tmp, r); return err })
	if err != nil {
		return err
	}
	if err = tmp.Sync(); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), localPath)
}
