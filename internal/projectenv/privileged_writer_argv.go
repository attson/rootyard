package projectenv

import "strings"

// encodeWindowsArgv implements the CRT/CommandLineToArgvW quoting rules for
// ShellExecuteExW. Its output goes to an executable, never a command interpreter.
func encodeWindowsArgv(args []string) string {
	encoded := make([]string, len(args))
	for i, arg := range args {
		var out strings.Builder
		out.WriteByte('"')
		slashes := 0
		for _, ch := range arg {
			if ch == '\\' {
				slashes++
				continue
			}
			if ch == '"' {
				out.WriteString(strings.Repeat("\\", slashes*2+1))
			} else {
				out.WriteString(strings.Repeat("\\", slashes))
			}
			out.WriteRune(ch)
			slashes = 0
		}
		out.WriteString(strings.Repeat("\\", slashes*2))
		out.WriteByte('"')
		encoded[i] = out.String()
	}
	return strings.Join(encoded, " ")
}
