package projectenv

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

func estimateSkillTokens(ctx context.Context, paths Paths, resource SkillResource, remaining *int64) SkillTokenEstimate {
	estimate := SkillTokenEstimate{SkillID: resource.ID, Name: resource.Name, ContentHash: resource.ContentHash, EntryTokens: EstimateTextTokens(resource.Name + "\n" + resource.Description)}
	unavailable := func() SkillTokenEstimate {
		estimate.Error = "Skill artifact unavailable, changed, or exceeds the estimate limit."
		return estimate
	}
	if !safeResourceRelativePath(resource.ID) || strings.Contains(resource.ID, "/") || resource.Artifact != "skills/"+resource.ID {
		return unavailable()
	}
	root, err := openSkillReadRoot(paths)
	if err != nil {
		return unavailable()
	}
	defer root.Close()
	artifact, err := openSkillChild(root, resource.ID, true)
	if err != nil {
		return unavailable()
	}
	defer artifact.Close()
	tree, err := readTokenEstimateTree(ctx, artifact, remaining)
	if err != nil {
		return unavailable()
	}
	if tree.inspection.ContentHash != resource.ContentHash || !reflect.DeepEqual(tree.inspection.Files, resource.Files) {
		return unavailable()
	}
	for _, file := range tree.files {
		if !tokenEstimateText(file.data) {
			estimate.SkippedFiles++
			continue
		}
		estimate.TextFiles++
		if file.name == "SKILL.md" {
			estimate.BodyTokens = EstimateTextTokens(string(tokenSkillBody(file.data)))
		} else {
			estimate.AdditionalTokens += EstimateTextTokens(string(file.data))
		}
	}
	estimate.Complete = true
	return estimate
}

// Read the canonical tree through held, no-follow handles, applying both request
// and artifact budgets. Use the importer's hash (including names and modes) so
// missing, unlisted, replaced and edited files never become trustworthy zeros.
func readTokenEstimateTree(ctx context.Context, root *os.File, remaining *int64) (skillTree, error) {
	tree, _, err := readObservedTokenEstimateTree(ctx, root, remaining)
	return tree, err
}

// Retain metadata for every entry, including directories. Native sources are
// mutable, so checking only files while reading them misses later edits and
// additions in directories whose enumeration has already finished.
type tokenEstimateTreeObservation struct {
	rootPath string
	entries  map[string]os.FileInfo
}

func readObservedTokenEstimateTree(ctx context.Context, root *os.File, remaining *int64) (skillTree, tokenEstimateTreeObservation, error) {
	tree := skillTree{inspection: SkillInspection{Files: []string{}}}
	observation := tokenEstimateTreeObservation{rootPath: root.Name(), entries: map[string]os.FileInfo{}}
	artifactRemaining := maxSkillArtifactBytes
	var walk func(*os.File, string) error
	walk = func(dir *os.File, relative string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		before, err := dir.Stat()
		if err != nil {
			return err
		}
		observation.entries[relative] = before
		entries, err := dir.ReadDir(-1)
		if err != nil {
			return err
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			name := filepath.ToSlash(filepath.Join(relative, entry.Name()))
			if !safeResourceRelativePath(name) {
				return newError(ErrInvalidSkill, "unsafe artifact entry", "")
			}
			info, err := transactionInfo(dir, entry.Name())
			if err != nil {
				return err
			}
			if !info.IsDir() && !info.Mode().IsRegular() {
				return newError(ErrSkillLinkUnsafe, "unsafe artifact entry", "")
			}
			file, err := openSkillChild(dir, entry.Name(), info.IsDir())
			if err != nil {
				return err
			}
			err = func() error {
				defer file.Close()
				opened, err := file.Stat()
				if err != nil {
					return err
				}
				if !sameNativeFileState(info, opened) {
					return newError(ErrStalePlan, "artifact changed", "")
				}
				if info.IsDir() {
					return walk(file, name)
				}
				limit := artifactRemaining
				if *remaining < limit {
					limit = *remaining
				}
				if info.Size() > limit {
					return newError(ErrInvalidSkill, "artifact exceeds estimate limit", "")
				}
				data, err := io.ReadAll(io.LimitReader(&tokenContextReader{ctx: ctx, reader: file}, limit))
				artifactRemaining -= int64(len(data))
				*remaining -= int64(len(data))
				if err != nil {
					return err
				}
				if int64(len(data)) > limit {
					return newError(ErrInvalidSkill, "artifact exceeds estimate limit", "")
				}
				current, err := file.Stat()
				if err != nil {
					return err
				}
				if !sameNativeFileState(opened, current) {
					return newError(ErrStalePlan, "artifact changed", "")
				}
				observation.entries[name] = current
				mode := os.FileMode(0644)
				if info.Mode().Perm()&0111 != 0 {
					mode = 0755
				}
				tree.files = append(tree.files, skillFile{name: name, mode: mode, data: data})
				return nil
			}()
			if err != nil {
				return err
			}
		}
		after, err := dir.Stat()
		if err != nil {
			return err
		}
		if !sameNativeFileState(before, after) {
			return newError(ErrStalePlan, "artifact directory changed", "")
		}
		return nil
	}
	if err := walk(root, ""); err != nil {
		return skillTree{}, tokenEstimateTreeObservation{}, err
	}
	if err := observation.validate(ctx); err != nil {
		return skillTree{}, tokenEstimateTreeObservation{}, err
	}
	tree, err := finishSkillTree(tree)
	return tree, observation, err
}

// Reopen each directory relative to a held no-follow root and compare both the
// complete entry inventory and file states. This does not reread source bytes or
// spend the content budget twice. The same observation can be checked again just
// before returning a native estimate after other providers have been inspected.
func (observation tokenEstimateTreeObservation) validate(ctx context.Context) error {
	root, err := openSkillAbsoluteDir(observation.rootPath)
	if err != nil {
		return err
	}
	defer root.Close()
	seen := 0
	var walk func(*os.File, string) error
	walk = func(dir *os.File, relative string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		before, err := dir.Stat()
		if err != nil {
			return err
		}
		expected, ok := observation.entries[relative]
		if !ok || !sameNativeFileState(expected, before) {
			return newError(ErrStalePlan, "artifact directory changed", "")
		}
		seen++
		entries, err := dir.ReadDir(-1)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			name := filepath.ToSlash(filepath.Join(relative, entry.Name()))
			expected, ok := observation.entries[name]
			if !ok {
				return newError(ErrStalePlan, "artifact inventory changed", "")
			}
			info, err := transactionInfo(dir, entry.Name())
			if err != nil {
				return err
			}
			if !sameNativeFileState(expected, info) {
				return newError(ErrStalePlan, "artifact entry changed", "")
			}
			if info.IsDir() {
				child, err := openSkillChild(dir, entry.Name(), true)
				if err != nil {
					return err
				}
				err = walk(child, name)
				child.Close()
				if err != nil {
					return err
				}
			} else {
				seen++
			}
		}
		after, err := dir.Stat()
		if err != nil {
			return err
		}
		if !sameNativeFileState(before, after) {
			return newError(ErrStalePlan, "artifact directory changed", "")
		}
		return nil
	}
	if err := walk(root, ""); err != nil {
		return err
	}
	if seen != len(observation.entries) {
		return newError(ErrStalePlan, "artifact inventory changed", "")
	}
	return nil
}

type tokenContextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r *tokenContextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}
func tokenEstimateText(data []byte) bool {
	if !utf8.Valid(data) {
		return false
	}
	for _, r := range string(data) {
		if unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' && r != '\f' {
			return false
		}
	}
	return true
}
func tokenSkillBody(markdown []byte) []byte {
	lines := bytes.SplitAfter(markdown, []byte("\n"))
	for index := 1; index < len(lines); index++ {
		if bytes.Equal(bytes.TrimRight(lines[index], "\r\n"), []byte("---")) {
			return bytes.Join(lines[index+1:], nil)
		}
	}
	return nil
}
