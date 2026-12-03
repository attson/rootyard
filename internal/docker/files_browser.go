package docker

import (
	"context"
	"errors"
	"path"
	"strings"
	"time"
	"unicode/utf8"
)

// Exclusive creation never truncates an existing file or follows a destination link.
const createContainerPathScript = `set -eu
if [ -e "$1" ] || [ -L "$1" ]; then printf '%s\n' 'destination_exists: choose a different filename' >&2; exit 1; fi
if [ "$2" = directory ]; then mkdir -- "$1"
else set -C; : > "$1"; fi
`

func (c *Client) createPath(ctx context.Context, id, p, kind string) error {
	clean, err := validateContainerPath(id, p)
	if err != nil {
		return err
	}
	res := c.exec(ctx, c.Command(), "exec", id, "sh", "-c", createContainerPathScript, "rootyard-create", clean, kind)
	if res.Err != nil {
		return res.Err
	}
	if res.ExitCode != 0 {
		return fileCommandError(res)
	}
	return nil
}
func (c *Client) CreateFile(ctx context.Context, id, p string) error {
	return c.createPath(ctx, id, p, "file")
}
func (c *Client) Mkdir(ctx context.Context, id, p string) error {
	return c.createPath(ctx, id, p, "directory")
}

// Linux GNU and BusyBox mv support -nT: never replace a destination or treat it as
// a directory to move into. Modern GNU uses renameat2(RENAME_NOREPLACE); BusyBox
// may check then rename, so this is not a lock against concurrent container writers.
// The BSD fallback also permits exercising the static shell against local fixtures.
const mutateContainerPathScript = `set -eu
export LC_ALL=C
action=$1; source=$2; destination=$3
fail() { printf '%s\n' "$1" >&2; exit 1; }
exists() { [ -e "$1" ] || [ -L "$1" ]; }
[ ! -L "$source" ] || fail 'unsupported_type: symbolic links cannot be changed'
[ -f "$source" ] || [ -d "$source" ] || fail 'unsupported_type: source must be an existing regular file or directory'
source_dir=0; [ ! -d "$source" ] || source_dir=1
source_parent=${source%/*}; [ -n "$source_parent" ] || source_parent=/
source_real=$(cd -P -- "$source_parent" && printf '%s/' "$PWD")
source_real=${source_real%/}/${source##*/}
stage=
make_removable() {
  [ ! -L "$1" ] && [ -d "$1" ] || return 0
  chmod -- u+rwx "$1" || return
  for child in "$1"/* "$1"/.[!.]* "$1"/..?*; do
    exists "$child" || continue
    make_removable "$child" || return
  done
}
cleanup() {
  cleanup_status=$?
  trap - EXIT
  if [ -n "$stage" ]; then
    if ! make_removable "$stage" || ! rm -rf -- "$stage"; then
      printf '%s\n' "cleanup_failed: could not remove temporary directory $stage" >&2
      [ "$cleanup_status" -ne 0 ] || cleanup_status=1
    fi
  fi
  exit "$cleanup_status"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
count=0
check_tree() {
  count=$((count + 1))
  [ "$count" -le 50000 ] || fail 'entry_limit: more than 50000 entries'
  [ "$2" -le 128 ] || fail 'depth_limit: more than 128 directory levels'
  if [ -L "$1" ]; then return 0
  elif [ -d "$1" ]; then
    [ -r "$1" ] && [ -x "$1" ] || fail 'permission denied reading directory'
    for child in "$1"/* "$1"/.[!.]* "$1"/..?*; do
      exists "$child" || continue
      check_tree "$child" "$(( $2 + 1 ))"
    done
  elif [ ! -f "$1" ]; then fail 'unsupported_type: recursive operation contains a special file'; fi
}
if [ "$action" = remove ]; then
  if [ "$source_dir" = 1 ]; then
    if [ "$destination" = recursive ]; then check_tree "$source" 0; rm -r -- "$source"
    else rmdir -- "$source"; fi
  else rm -- "$source"; fi
  exit 0
fi
parent=${destination%/*}; [ -n "$parent" ] || parent=/
[ -d "$parent" ] || fail 'destination parent is not a directory'
parent_real=$(cd -P -- "$parent" && printf '%s/' "$PWD")
parent_real=${parent_real%/}
base=${destination##*/}
destination_real=$parent_real/$base
if [ "$source_dir" = 1 ]; then
  case "$destination_real/" in "$source_real/"*)
    [ "$destination_real" = "$source_real" ] && [ "$action" != rename ] || fail 'copy_into_self: destination is inside source directory'
  esac
fi
if [ "$action" = rename ]; then
  exists "$destination" && fail 'destination_exists: choose a different filename'
else
  stem=$base; extension=
  if [ "$source_dir" = 0 ]; then
    case "$base" in *.*)
      stem=${base%.*}
      if [ -n "$stem" ]; then extension=.${base##*.}; else stem=$base; fi;;
    esac
  fi
  attempt=0
  while exists "$destination"; do
    attempt=$((attempt + 1))
    [ "$attempt" -le 10000 ] || fail 'destination_limit: cannot find a free filename'
    suffix=' copy'; [ "$attempt" -eq 1 ] || suffix=" copy $attempt"
    destination=${parent%/}/$stem$suffix$extension
  done
fi
publish() {
  exists "$2" && fail 'destination_exists: destination changed during operation'
  if mv --help >/dev/null 2>&1; then mv -nT -- "$1" "$2"
  else mv -n -- "$1" "$2"; fi
  exists "$1" && fail 'destination_exists: destination changed during operation'
  return 0
}
if [ "$action" = copy ]; then
  stage=$(mktemp -d "${parent%/}/.rootyard-copy.XXXXXXXXXX")
  copy_tree() {
    count=$((count + 1))
    [ "$count" -le 50000 ] || fail 'entry_limit: more than 50000 entries'
    [ "$3" -le 128 ] || fail 'depth_limit: more than 128 directory levels'
    if [ -L "$1" ]; then cp -P -- "$1" "$2"
    elif [ -d "$1" ]; then
      [ -r "$1" ] && [ -x "$1" ] || fail 'permission denied reading directory'
      mkdir -- "$2"
      for child in "$1"/* "$1"/.[!.]* "$1"/..?*; do
        exists "$child" || continue
        copy_tree "$child" "$2/${child##*/}" "$(( $3 + 1 ))"
      done
      mode=$(stat -c '%a' -- "$1" 2>/dev/null) || mode=$(stat -f '%Lp' -- "$1")
      chmod -- "$mode" "$2"
    elif [ -f "$1" ]; then cp -pP -- "$1" "$2"
    else fail 'unsupported_type: recursive operation contains a special file'; fi
  }
  copy_tree "$source" "$stage/item" 0
  publish "$stage/item" "$destination"
else
  if [ "$source_dir" = 1 ]; then check_tree "$source" 0; fi
  publish "$source" "$destination"
fi
printf '%s\000' "$destination"
`

func (c *Client) mutatePath(ctx context.Context, id, from, to, action string) (string, error) {
	source, err := validateContainerPath(id, from)
	if err != nil {
		return "", err
	}
	if source == "/" {
		return "", errors.New("container root cannot be changed")
	}
	destination := to
	if action != "remove" {
		destination, err = validateContainerPath(id, to)
		if err != nil {
			return "", err
		}
		if destination == "/" {
			return "", errors.New("container root cannot be changed")
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	res := c.exec(ctx, c.Command(), "exec", id, "sh", "-c", mutateContainerPathScript, "rootyard-mutate", action, source, destination)
	if res.Err != nil {
		return "", res.Err
	}
	if res.ExitCode != 0 {
		return "", fileCommandError(res)
	}
	if action == "remove" {
		return "", nil
	}
	if !strings.HasSuffix(res.Stdout, "\x00") || strings.Count(res.Stdout, "\x00") != 1 {
		return "", errors.New("invalid container mutation response")
	}
	written := strings.TrimSuffix(res.Stdout, "\x00")
	clean, err := validateContainerPath(id, written)
	if err != nil || clean != written || path.Dir(written) != path.Dir(destination) {
		return "", errors.New("invalid container mutation destination")
	}
	return written, nil
}

func (c *Client) RenamePath(ctx context.Context, id, from, to string) error {
	_, err := c.mutatePath(ctx, id, from, to, "rename")
	return err
}

func (c *Client) RemovePath(ctx context.Context, id, p string, recursive bool) error {
	mode := "nonrecursive"
	if recursive {
		mode = "recursive"
	}
	_, err := c.mutatePath(ctx, id, p, mode, "remove")
	return err
}

func (c *Client) CopyPath(ctx context.Context, id, from, to string) (string, error) {
	return c.mutatePath(ctx, id, from, to, "copy")
}

func (c *Client) MovePath(ctx context.Context, id, from, to string) (string, error) {
	return c.mutatePath(ctx, id, from, to, "move")
}

type FileSearchResults struct {
	Matches   []FileEntry `json:"matches"`
	Truncated bool        `json:"truncated"`
}

// Bounded POSIX traversal requires no find/grep installation. Do not follow links,
// enter virtual system filesystems, or walk generated dependency directories.
const searchContainerFilesScript = `set -eu
export LC_ALL=C
root=$1
[ -d "$root" ] && [ -r "$root" ] && [ -x "$root" ] || { printf '%s\n' 'not a readable directory' >&2; exit 1; }
count=0; bytes=0; truncated=0
walk() {
  if [ ! -r "$1" ] || [ ! -x "$1" ]; then truncated=1; return 0; fi
  for item in "${1%/}"/* "${1%/}"/.[!.]* "${1%/}"/..?*; do
    [ -e "$item" ] || [ -L "$item" ] || continue
    count=$((count + 1)); bytes=$((bytes + ${#item} + 16))
    if [ "$count" -gt 2000 ] || [ "$bytes" -gt 8388608 ]; then truncated=1; return 0; fi
    if [ -L "$item" ]; then kind=link
    elif [ -d "$item" ]; then kind=dir
    elif [ -f "$item" ]; then kind=file
    else kind=special; fi
    printf '%s\000%s\000' "$kind" "$item"
    if [ "$kind" = dir ]; then
      case "$item" in /proc|/sys|/dev) continue;; esac
      case "${item##*/}" in .git|node_modules|vendor|dist|build|target|.next|.nuxt|.vite|.scannerwork|.review-tmp|.review-reports) continue;; esac
      if [ "$2" -ge 32 ]; then truncated=1; continue; fi
      walk "$item" "$(( $2 + 1 ))"
      [ "$count" -le 2000 ] && [ "$bytes" -le 8388608 ] || return 0
    fi
  done
  return 0
}
walk "$root" 0
if [ "$truncated" = 1 ]; then printf 'limit\000\000'; fi
`

func (c *Client) SearchFiles(ctx context.Context, id, root, query string, limit int) (FileSearchResults, error) {
	result := FileSearchResults{Matches: make([]FileEntry, 0)}
	clean, err := validateContainerPath(id, root)
	if err != nil {
		return result, err
	}
	query = strings.TrimSpace(query)
	if !utf8.ValidString(query) || strings.ContainsRune(query, 0) || len(query) > 512 {
		return result, errors.New("invalid container filename search")
	}
	if query == "" {
		return result, nil
	}
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	res := c.exec(ctx, c.Command(), "exec", id, "sh", "-c", searchContainerFilesScript, "rootyard-search", clean)
	if res.Err != nil {
		return result, res.Err
	}
	if res.ExitCode != 0 {
		return result, fileCommandError(res)
	}
	if res.Stdout == "" {
		return result, nil
	}
	if len(res.Stdout) > 8*1024*1024 || !strings.HasSuffix(res.Stdout, "\x00") {
		return result, errors.New("invalid container search listing")
	}
	fields := strings.Split(strings.TrimSuffix(res.Stdout, "\x00"), "\x00")
	if len(fields)%2 != 0 {
		return result, errors.New("invalid container search listing")
	}
	prefix := strings.TrimSuffix(clean, "/") + "/"
	needle := strings.ToLower(query)
	for i := 0; i < len(fields); i += 2 {
		kind, p := fields[i], fields[i+1]
		if kind == "limit" && p == "" {
			result.Truncated = true
			continue
		}
		valid, validationErr := validateContainerPath(id, p)
		if validationErr != nil || valid != p || !strings.HasPrefix(p, prefix) || p == clean {
			return result, errors.New("invalid path in container search listing")
		}
		if kind != "file" && kind != "dir" && kind != "link" && kind != "special" {
			return result, errors.New("invalid type in container search listing")
		}
		if !strings.Contains(strings.ToLower(strings.TrimPrefix(p, prefix)), needle) {
			continue
		}
		if len(result.Matches) >= limit {
			result.Truncated = true
			continue
		}
		result.Matches = append(result.Matches, FileEntry{Name: path.Base(p), Path: p, IsDir: kind == "dir", IsSymlink: kind == "link", IsSpecial: kind == "special"})
	}
	return result, nil
}
