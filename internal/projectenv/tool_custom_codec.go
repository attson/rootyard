package projectenv

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"github.com/pelletier/go-toml/v2/unstable"
)

func setToolJSONPath(root map[string]json.RawMessage, path []string, value json.RawMessage) error {
	if len(path) == 1 {
		root[path[0]] = value
		return nil
	}
	child := map[string]json.RawMessage{}
	if raw, ok := root[path[0]]; ok {
		if json.Unmarshal(raw, &child) != nil || child == nil {
			return fmt.Errorf("native setting parent must be an object: %s", path[0])
		}
	}
	if err := setToolJSONPath(child, path[1:], value); err != nil {
		return err
	}
	raw, err := json.Marshal(child)
	root[path[0]] = raw
	return err
}
func nativeObjectPath(root map[string]any, path []string) (any, bool) {
	var current any = root
	for _, key := range path {
		object, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		current, ok = object[key]
		if !ok {
			return nil, false
		}
	}
	return current, true
}
func inlineSettingTOML(value any) (string, error) {
	switch v := value.(type) {
	case nil:
		return "", fmt.Errorf("TOML settings cannot represent null")
	case string:
		raw, _ := json.Marshal(v)
		return string(raw), nil
	case bool:
		return strconv.FormatBool(v), nil
	case json.Number:
		canonical, err := canonicalSettingNumber(string(v))
		if err != nil {
			return "", err
		}
		if !strings.Contains(canonical, ".") {
			if _, err := strconv.ParseInt(canonical, 10, 64); err != nil {
				return "", fmt.Errorf("TOML integer exceeds signed 64-bit range")
			}
		}
		return canonical, nil
	case []any:
		parts := []string{}
		for _, item := range v {
			part, err := inlineSettingTOML(item)
			if err != nil {
				return "", err
			}
			parts = append(parts, part)
		}
		return "[" + strings.Join(parts, ", ") + "]", nil
	case map[string]any:
		keys := make([]string, 0, len(v))
		for key := range v {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		parts := []string{}
		for _, key := range keys {
			part, err := inlineSettingTOML(v[key])
			if err != nil {
				return "", err
			}
			quoted, _ := json.Marshal(key)
			parts = append(parts, string(quoted)+" = "+part)
		}
		return "{ " + strings.Join(parts, ", ") + " }", nil
	}
	return "", fmt.Errorf("unsupported TOML setting value")
}

// Find a TOML value's end without consuming its trailing comment. The parser
// has already validated syntax; this scanner only tracks delimiters and strings.
func settingTOMLValueEnd(data []byte, start int) (int, error) {
	depth := 0
	quote := byte(0)
	triple := false
	for i := start; i < len(data); i++ {
		c := data[i]
		if quote != 0 {
			if c == '\\' && quote == '"' {
				i++
				continue
			}
			if c == quote {
				if triple {
					if i+2 < len(data) && data[i+1] == quote && data[i+2] == quote {
						quote = 0
						triple = false
						i += 2
					}
				} else {
					quote = 0
				}
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			if i+2 < len(data) && data[i+1] == c && data[i+2] == c {
				triple = true
				i += 2
			}
			continue
		}
		switch c {
		case '[', '{':
			depth++
		case ']', '}':
			depth--
		case '#':
			if depth == 0 {
				return trimSettingValueEnd(data, start, i), nil
			}
			for i < len(data) && data[i] != '\n' {
				i++
			}
		case '\n', '\r':
			if depth == 0 {
				return trimSettingValueEnd(data, start, i), nil
			}
		}
		if depth < 0 {
			return 0, fmt.Errorf("ambiguous TOML setting")
		}
	}
	if quote != 0 || depth != 0 {
		return 0, fmt.Errorf("ambiguous TOML setting")
	}
	return trimSettingValueEnd(data, start, len(data)), nil
}
func trimSettingValueEnd(data []byte, start, end int) int {
	for end > start && (data[end-1] == ' ' || data[end-1] == '\t') {
		end--
	}
	return end
}

// Apply only selected values. Explicit table assignments and dotted assignments
// retain every unrelated byte; inline parent objects and array tables fail closed.
func mergeToolTOMLSettings(data []byte, settings map[string]json.RawMessage) ([]byte, error) {
	if len(settings) == 0 {
		return data, nil
	}
	var root map[string]any
	if err := toml.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(settings))
	for key := range settings {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := append([]byte{}, data...)
	for _, selected := range keys {
		decoder := json.NewDecoder(bytes.NewReader(settings[selected]))
		decoder.UseNumber()
		var value any
		if err := decoder.Decode(&value); err != nil {
			return nil, err
		}
		encoded, err := inlineSettingTOML(value)
		if err != nil {
			return nil, err
		}
		var native map[string]any
		if err := toml.Unmarshal(out, &native); err != nil {
			return nil, err
		}
		path := strings.Split(selected, ".")
		parent := strings.Join(path[:len(path)-1], ".")
		parser := unstable.Parser{}
		parser.Reset(out)
		table := ""
		arrayTable := false
		found := false
		insert := 0
		parentFound := parent == ""
		assignedPaths := []string{}
		arrayPaths := []string{}
		type edit struct {
			start, end  int
			replacement string
		}
		var change *edit
		for parser.NextExpression() {
			e := parser.Expression()
			it := e.Key()
			segments := []string{}
			lastKeyEnd := 0
			offset := 0
			for it.Next() {
				node := it.Node()
				if len(segments) == 0 {
					offset = int(node.Raw.Offset)
				}
				segments = append(segments, string(node.Data))
				lastKeyEnd = int(node.Raw.Offset + node.Raw.Length)
			}
			if e.Kind == unstable.Table || e.Kind == unstable.ArrayTable {
				lineStart := bytes.LastIndexByte(out[:offset], '\n') + 1
				if table == parent && !arrayTable {
					insert = lineStart
				}
				table = nativeTOMLPath(segments)
				arrayTable = e.Kind == unstable.ArrayTable
				if arrayTable {
					arrayPaths = append(arrayPaths, table)
				}
				if table == parent && !arrayTable {
					parentFound = true
					insert = len(out)
				}
				continue
			}
			if e.Kind != unstable.KeyValue {
				continue
			}
			full := nativeTOMLPath(segments)
			if table != "" {
				full = table + "." + full
			}
			assignedPaths = append(assignedPaths, full)
			if full != selected {
				continue
			}
			if arrayTable {
				return nil, fmt.Errorf("selected setting uses array table: %s", selected)
			}
			eq := bytes.IndexByte(out[lastKeyEnd:], '=')
			if eq < 0 {
				return nil, fmt.Errorf("ambiguous TOML assignment")
			}
			start := lastKeyEnd + eq + 1
			for start < len(out) && (out[start] == ' ' || out[start] == '\t') {
				start++
			}
			end, err := settingTOMLValueEnd(out, start)
			if err != nil {
				return nil, err
			}
			change = &edit{start, end, encoded}
			found = true
		}
		if err := parser.Error(); err != nil {
			return nil, err
		}
		// A regular table header beneath an array table still addresses an array
		// element. Reject its entire subtree before considering an exact match.
		for _, prefix := range arrayPaths {
			if pathsOverlap(selected, prefix) {
				return nil, fmt.Errorf("selected setting uses array table: %s", selected)
			}
		}
		if found {
			out = append(append(append([]byte{}, out[:change.start]...), []byte(change.replacement)...), out[change.end:]...)
			continue
		}
		if _, exists := nativeObjectPath(native, path); exists {
			return nil, fmt.Errorf("selected setting uses inline or ambiguous TOML: %s", selected)
		}
		// Existing inline/scalar parents and array tables have no unique assignment to edit.
		for _, prefix := range assignedPaths {
			if strings.HasPrefix(selected, prefix+".") {
				return nil, fmt.Errorf("selected setting parent uses inline or ambiguous TOML: %s", selected)
			}
		}
		if parentFound {
			if table == parent && !arrayTable {
				insert = len(out)
			}
			line := path[len(path)-1] + " = " + encoded + "\n"
			if insert > 0 && out[insert-1] != '\n' {
				line = "\n" + line
			}
			out = append(append(append([]byte{}, out[:insert]...), []byte(line)...), out[insert:]...)
		} else {
			if len(out) > 0 && out[len(out)-1] != '\n' {
				out = append(out, '\n')
			}
			out = append(out, []byte("\n["+parent+"]\n"+path[len(path)-1]+" = "+encoded+"\n")...)
		}
	}
	var verified map[string]any
	if err := toml.Unmarshal(out, &verified); err != nil {
		return nil, err
	}
	return out, nil
}

// A quoted key containing a dot names one literal key, not a nested path.
// Mark such AST paths so they can never match the registry's object paths.
func nativeTOMLPath(segments []string) string {
	for _, segment := range segments {
		if strings.Contains(segment, ".") {
			return "\x00" + strings.Join(segments, "\x00")
		}
	}
	return strings.Join(segments, ".")
}
