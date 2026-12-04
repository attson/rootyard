package projectenv

import (
	"regexp"
	"strings"
)

var gitSettingKeyPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]*(\.[A-Za-z0-9_-]+)*\.[A-Za-z][A-Za-z0-9-]*$`)

// ValidateGitSettingKey accepts native section[.subsection].variable keys without
// option prefixes, control characters, quoting or shell syntax.
func ValidateGitSettingKey(key string) error {
	if !gitSettingKeyPattern.MatchString(key) || strings.ContainsAny(key, "\x00\r\n") {
		return newError(ErrInvalidEnvironment, "invalid Git setting key", key)
	}
	return nil
}
