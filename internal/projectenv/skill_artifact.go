package projectenv

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const maxSkillArtifactBytes int64 = 32 << 20

type SkillInspection struct {
	Name        string
	Description string
	ContentHash string
	Files       []string
}

// SkillArtifactStore owns immutable copies, but never publishes configuration metadata.
// Callers serialize Import with their authoritative configuration update and remove
// a newly created artifact if that update fails.
type SkillArtifactStore struct {
	paths    Paths
	newID    func(string) (string, error)
	now      func() time.Time
	maxBytes int64
	rename   func(string, string) error
}

func NewSkillArtifactStore(paths Paths) *SkillArtifactStore {
	return &SkillArtifactStore{
		paths:    paths,
		newID:    generateOpaqueID,
		now:      time.Now,
		maxBytes: maxSkillArtifactBytes,
		rename:   os.Rename,
	}
}

type skillFile struct {
	name string
	mode os.FileMode
	data []byte
}

type skillTree struct {
	inspection SkillInspection
	files      []skillFile
	dirs       []string
}

func (s *SkillArtifactStore) Inspect(ctx context.Context, source string) (SkillInspection, error) {
	root, err := skillRoot(ctx, source)
	if err != nil {
		return SkillInspection{}, err
	}
	tree, err := s.inspectTree(ctx, root)
	if err != nil {
		return SkillInspection{}, err
	}
	return tree.inspection, nil
}

// skillRoot follows the native, optionally symlinked Skill folder exactly once.
func skillRoot(ctx context.Context, source string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if strings.TrimSpace(source) == "" {
		return "", newError(ErrInvalidSkill, "Skill directory is required", "")
	}
	abs, err := filepath.Abs(source)
	if err != nil {
		return "", skillError(ErrInvalidSkill, "resolve Skill directory", err)
	}
	root, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", skillError(ErrSkillLinkUnsafe, "resolve Skill directory", err)
	}
	info, err := os.Stat(root)
	if err != nil {
		return "", skillError(ErrInvalidSkill, "inspect Skill directory", err)
	}
	if !info.IsDir() {
		return "", newError(ErrInvalidSkill, "Skill root is not a directory", source)
	}
	return root, nil
}

func (s *SkillArtifactStore) byteLimit() int64 {
	if s.maxBytes > 0 && s.maxBytes < maxSkillArtifactBytes {
		return s.maxBytes
	}
	return maxSkillArtifactBytes
}

func (s *SkillArtifactStore) inspectTree(ctx context.Context, root string) (skillTree, error) {
	tree := skillTree{inspection: SkillInspection{Files: []string{}}}
	var total int64
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			return skillError(ErrInvalidSkill, "walk Skill directory", walkErr)
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		name := filepath.ToSlash(rel)
		if !safeResourceRelativePath(name) {
			return newError(ErrInvalidSkill, "unsafe Skill file name", name)
		}
		if entry.IsDir() {
			tree.dirs = append(tree.dirs, name)
			return nil
		}
		file, err := readSkillFile(ctx, root, name, s.byteLimit()-total, true)
		if err != nil {
			return err
		}
		total += int64(len(file.data))
		tree.files = append(tree.files, file)
		return nil
	})
	if err != nil {
		return skillTree{}, err
	}
	return finishSkillTree(tree)
}

func finishSkillTree(tree skillTree) (skillTree, error) {
	sort.Slice(tree.files, func(i, j int) bool { return tree.files[i].name < tree.files[j].name })
	hash := sha256.New()
	var markdown []byte
	for _, file := range tree.files {
		tree.inspection.Files = append(tree.inspection.Files, file.name)
		// Delimit every field so different path/content boundaries cannot collide.
		fmt.Fprintf(hash, "%s\x00%04o\x00%d\x00", file.name, file.mode, len(file.data))
		_, _ = hash.Write(file.data)
		if file.name == "SKILL.md" {
			markdown = file.data
		}
	}
	name, description, err := parseSkillMarkdown(markdown)
	if err != nil {
		return skillTree{}, err
	}
	tree.inspection.Name = name
	tree.inspection.Description = description
	tree.inspection.ContentHash = hex.EncodeToString(hash.Sum(nil))
	return tree, nil
}

// readSkillFile resolves only leaf file links; directory links are never traversed.
// Every read is bounded, including files that grow after their initial stat.
func readSkillFile(ctx context.Context, root, name string, limit int64, allowLink bool) (skillFile, error) {
	return readSkillFileAtDepth(ctx, root, name, limit, allowLink, 0)
}

func readSkillFileAtDepth(ctx context.Context, root, name string, limit int64, allowLink bool, depth int) (skillFile, error) {
	if depth >= 40 {
		return skillFile{}, newError(ErrSkillLinkUnsafe, "Skill link chain is recursive or too deep", name)
	}

	if err := ctx.Err(); err != nil {
		return skillFile{}, err
	}
	path := root
	parts := strings.Split(name, "/")
	for i, part := range parts {
		path = filepath.Join(path, part)
		info, err := os.Lstat(path)
		if err != nil {
			code := ErrInvalidSkill
			if depth > 0 {
				code = ErrSkillLinkUnsafe
			}
			return skillFile{}, skillError(code, "inspect Skill file", err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			if !allowLink || i != len(parts)-1 {
				return skillFile{}, newError(ErrSkillLinkUnsafe, "Skill directory links are unsafe", name)
			}
			target, err := os.Readlink(path)
			if err != nil {
				return skillFile{}, skillError(ErrSkillLinkUnsafe, "resolve Skill file link", err)
			}
			resolved, err := resolveSkillLinkTarget(root, filepath.Dir(path), target)
			if err != nil {
				return skillFile{}, err
			}
			// Resolve one hop at a time: EvalSymlinks would hide external hops and
			// directory links behind a final target that happens to be inside root.
			relative, err := filepath.Rel(root, resolved)
			if err != nil {
				return skillFile{}, err
			}
			result, err := readSkillFileAtDepth(ctx, root, filepath.ToSlash(relative), limit, true, depth+1)
			result.name = name
			return result, err
		}
		if i < len(parts)-1 {
			if !info.IsDir() {
				return skillFile{}, newError(ErrInvalidSkill, "Skill parent is not a directory", name)
			}
			continue
		}
		if !info.Mode().IsRegular() {
			code := ErrInvalidSkill
			if depth > 0 {
				code = ErrSkillLinkUnsafe
			}
			return skillFile{}, newError(code, "Skill entry is not a regular file", name)
		}
		if info.Size() > limit {
			return skillFile{}, newError(ErrInvalidSkill, "Skill exceeds maximum total size", name)
		}
		file, err := os.Open(path)
		if err != nil {
			return skillFile{}, skillError(ErrInvalidSkill, "open Skill file", err)
		}
		opened, statErr := file.Stat()
		if statErr != nil || !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
			_ = file.Close()
			return skillFile{}, newError(ErrSkillLinkUnsafe, "Skill file changed during inspection", name)
		}
		data, readErr := io.ReadAll(io.LimitReader(file, limit+1))
		closeErr := file.Close()
		if readErr != nil {
			return skillFile{}, skillError(ErrInvalidSkill, "read Skill file", readErr)
		}
		if closeErr != nil {
			return skillFile{}, skillError(ErrInvalidSkill, "close Skill file", closeErr)
		}
		if int64(len(data)) > limit {
			return skillFile{}, newError(ErrInvalidSkill, "Skill exceeds maximum total size", name)
		}
		if err := ctx.Err(); err != nil {
			return skillFile{}, err
		}
		mode := os.FileMode(0644)
		if opened.Mode().Perm()&0111 != 0 {
			mode = 0755
		}
		return skillFile{name: name, mode: mode, data: data}, nil
	}
	return skillFile{}, newError(ErrInvalidSkill, "Skill file path is empty", name)
}

func parseSkillMarkdown(data []byte) (string, string, error) {
	// Frontmatter must start on the first line; Markdown after its closing
	// delimiter is deliberately not interpreted as YAML.
	lines := bytes.Split(data, []byte("\n"))
	if len(lines) < 3 || string(bytes.TrimSuffix(lines[0], []byte("\r"))) != "---" {
		return "", "", newError(ErrInvalidSkill, "SKILL.md requires leading YAML frontmatter", "")
	}
	end := 0
	for i := 1; i < len(lines); i++ {
		if string(bytes.TrimSuffix(lines[i], []byte("\r"))) == "---" {
			end = i
			break
		}
	}
	if end == 0 {
		return "", "", newError(ErrInvalidSkill, "SKILL.md frontmatter is not closed", "")
	}
	var document yaml.Node
	if err := yaml.Unmarshal(bytes.Join(lines[1:end], []byte("\n")), &document); err != nil {
		return "", "", skillError(ErrInvalidSkill, "parse Skill frontmatter", err)
	}
	if len(document.Content) != 1 || document.Content[0].Kind != yaml.MappingNode {
		return "", "", newError(ErrInvalidSkill, "Skill frontmatter must be a mapping", "")
	}
	// Decode also rejects duplicate keys, including unknown metadata keys.
	var metadata map[string]any
	if err := document.Decode(&metadata); err != nil {
		return "", "", skillError(ErrInvalidSkill, "parse Skill metadata", err)
	}
	name, nameOK := metadata["name"].(string)
	descriptionValue, descriptionPresent := metadata["description"]
	description, descriptionOK := descriptionValue.(string)
	if !nameOK || strings.TrimSpace(name) == "" || (descriptionPresent && !descriptionOK) {
		return "", "", newError(ErrInvalidSkill, "Skill name must be a non-empty string and description must be a string when present", "")
	}
	return strings.TrimSpace(name), strings.TrimSpace(description), nil
}

func (s *SkillArtifactStore) Import(ctx context.Context, source string, existing []SkillResource) (SkillResource, bool, error) {
	root, err := skillRoot(ctx, source)
	if err != nil {
		return SkillResource{}, false, err
	}
	original, err := s.inspectTree(ctx, root)
	if err != nil {
		return SkillResource{}, false, err
	}
	for _, resource := range existing {
		if resource.Name == original.inspection.Name && strings.EqualFold(resource.ContentHash, original.inspection.ContentHash) {
			return resource, false, nil
		}
	}
	id, err := s.newID("skill_")
	if err != nil {
		return SkillResource{}, false, err
	}
	if !safeResourceRelativePath(id) || strings.Contains(id, "/") {
		return SkillResource{}, false, newError(ErrInvalidSkill, "unsafe Skill resource ID", id)
	}
	resource := SkillResource{
		ID:          id,
		Name:        original.inspection.Name,
		Description: original.inspection.Description,
		ContentHash: original.inspection.ContentHash,
		Artifact:    "skills/" + id,
		Files:       original.inspection.Files,
		CreatedAt:   s.now().UTC().Format(time.RFC3339Nano),
	}
	if err := ctx.Err(); err != nil {
		return SkillResource{}, false, err
	}
	if err := os.MkdirAll(s.paths.Skills, 0755); err != nil {
		return SkillResource{}, false, err
	}
	destination := filepath.Join(s.paths.Skills, id)
	if _, err := os.Lstat(destination); !os.IsNotExist(err) {
		if err == nil {
			err = newError(ErrInvalidSkill, "Skill artifact ID already exists", id)
		}
		return SkillResource{}, false, err
	}
	temp, err := os.MkdirTemp(s.paths.Skills, ".skill-"+id+".tmp-*")
	if err != nil {
		return SkillResource{}, false, err
	}
	defer func() { _ = os.RemoveAll(temp) }()
	// Copy fresh source bytes, then compare the complete staged tree with the
	// inspected version. Source edits, additions, or mode changes cannot silently
	// become a different immutable version under the original hash.
	fresh, err := s.inspectTree(ctx, root)
	if err != nil {
		return SkillResource{}, false, err
	}
	for _, dir := range fresh.dirs {
		if err := os.MkdirAll(filepath.Join(temp, filepath.FromSlash(dir)), 0755); err != nil {
			return SkillResource{}, false, err
		}
	}
	for _, file := range fresh.files {
		if err := ctx.Err(); err != nil {
			return SkillResource{}, false, err
		}
		if err := atomicWriteFile(filepath.Join(temp, filepath.FromSlash(file.name)), file.data, file.mode); err != nil {
			return SkillResource{}, false, err
		}
	}
	// Flush children before parents, including empty directories.
	for i := len(fresh.dirs) - 1; i >= 0; i-- {
		if err := syncDirectory(filepath.Join(temp, filepath.FromSlash(fresh.dirs[i]))); err != nil {
			return SkillResource{}, false, err
		}
	}
	if err := syncDirectory(temp); err != nil {
		return SkillResource{}, false, err
	}
	staged, err := s.inspectTree(ctx, temp)
	if err != nil {
		return SkillResource{}, false, err
	}
	if staged.inspection.ContentHash != original.inspection.ContentHash {
		return SkillResource{}, false, newError(ErrInvalidSkill, "Skill changed during import", source)
	}
	if err := ctx.Err(); err != nil {
		return SkillResource{}, false, err
	}
	if err := s.rename(temp, destination); err != nil {
		return SkillResource{}, false, err
	}
	if err := syncDirectory(s.paths.Skills); err != nil {
		_ = os.RemoveAll(destination)
		_ = syncDirectory(s.paths.Skills)
		return SkillResource{}, false, err
	}
	return resource, true, nil
}

// ReadFile exposes only the regular files listed in authoritative metadata.
func (s *SkillArtifactStore) ReadFile(resource SkillResource, name string) ([]byte, error) {
	if !safeResourceRelativePath(resource.ID) || strings.Contains(resource.ID, "/") || resource.Artifact != "skills/"+resource.ID || !safeResourceRelativePath(name) {
		return nil, newError(ErrInvalidSkill, "unsafe Skill artifact or file path", name)
	}
	listed := false
	for _, file := range resource.Files {
		if file == name {
			listed = true
			break
		}
	}
	if !listed {
		return nil, newError(ErrInvalidSkill, "Skill file is not listed", name)
	}
	root, err := openSkillReadRoot(s.paths)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return readSkillArtifact(root, resource.ID+"/"+name, s.byteLimit())
}

func skillError(code ErrorCode, message string, cause error) error {
	return &Error{Code: code, Message: message, Detail: cause.Error(), Cause: cause}
}

// Validate each native component before reducing . or ..; cleaning first can
// turn a broken target such as missing/../SKILL.md into an existing file.
func resolveSkillLinkTarget(root, parent, target string) (string, error) {
	current := parent
	raw := filepath.ToSlash(target)
	if filepath.IsAbs(target) {
		rootSlash := filepath.ToSlash(root)
		compareRoot, compareTarget := rootSlash, raw
		if runtime.GOOS == "windows" {
			compareRoot = strings.ToLower(compareRoot)
			compareTarget = strings.ToLower(compareTarget)
		}
		if compareTarget == compareRoot {
			return root, nil
		}
		if !strings.HasPrefix(compareTarget, compareRoot+"/") {
			return "", newError(ErrSkillLinkUnsafe, "Skill link escapes its directory", target)
		}
		current = root
		raw = raw[len(rootSlash)+1:]
	}
	if strings.HasSuffix(raw, "/") {
		return "", newError(ErrSkillLinkUnsafe, "Skill file link requires a regular target", target)
	}
	parts := strings.Split(raw, "/")
	for i, part := range parts {
		switch part {
		case "", ".":
			continue
		case "..":
			if normalizePath(current) == normalizePath(root) {
				return "", newError(ErrSkillLinkUnsafe, "Skill link escapes its directory", target)
			}
			current = filepath.Dir(current)
		default:
			current = filepath.Join(current, part)
			info, err := os.Lstat(current)
			if err != nil {
				return "", skillError(ErrSkillLinkUnsafe, "resolve Skill link component", err)
			}
			if i < len(parts)-1 && (!info.IsDir() || info.Mode()&os.ModeSymlink != 0) {
				return "", newError(ErrSkillLinkUnsafe, "Skill link traverses a non-directory or linked directory", target)
			}
		}
	}
	if !PathContains(root, current) {
		return "", newError(ErrSkillLinkUnsafe, "Skill link escapes its directory", target)
	}
	return current, nil
}

// ArtifactPath validates the immutable artifact and all listed files before an
// external application opens it. Only authoritative resource metadata is accepted.
func (s *SkillArtifactStore) ArtifactPath(ctx context.Context, resource SkillResource) (string, error) {
	return skillPlanArtifact(ctx, s.paths, resource)
}
