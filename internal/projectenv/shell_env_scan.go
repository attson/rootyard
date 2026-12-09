package projectenv

import (
	"bytes"
	"fmt"
	"strings"
	"time"
)

const (
	shellEnvironmentOutputLimit = 64 * 1024
	shellEnvironmentMarker      = "rootyard-shell-env-v1"
	shellEnvironmentEnd         = "rootyard-shell-env-end"
	shellEnvironmentTimeout     = 5 * time.Second
)

type shellEnvironment struct {
	Name   string
	Path   string
	Values map[string]string
}

type shellEnvironmentExecutable struct {
	Name string
	Path string
}

type limitedShellOutput struct {
	data     bytes.Buffer
	limit    int
	exceeded bool
}

func (output *limitedShellOutput) Write(data []byte) (int, error) {
	available := output.limit - output.data.Len()
	if available > 0 {
		written := len(data)
		if written > available {
			written = available
		}
		_, _ = output.data.Write(data[:written])
	}
	if len(data) > available {
		output.exceeded = true
	}
	return len(data), nil
}

func shellEnvironmentCommand(variables []string) string {
	var command strings.Builder
	command.WriteString("printf '\\0" + shellEnvironmentMarker + "\\0';")
	for _, variable := range variables {
		command.WriteString("if [ \"${" + variable + "+x}\" = x ]; then printf '" + variable + "\\0%s\\0' \"$" + variable + "\"; fi;")
	}
	command.WriteString("printf '" + shellEnvironmentEnd + "\\0'")
	return command.String()
}

func parseShellEnvironmentOutput(data []byte, variables []string) (map[string]string, error) {
	allowed := make(map[string]struct{}, len(variables))
	for _, variable := range variables {
		allowed[variable] = struct{}{}
	}
	parts := bytes.Split(data, []byte{0})
	for start, part := range parts {
		if string(part) != shellEnvironmentMarker {
			continue
		}
		values := map[string]string{}
		for index := start + 1; index < len(parts); {
			name := string(parts[index])
			if name == shellEnvironmentEnd {
				return values, nil
			}
			if _, ok := allowed[name]; !ok || index+1 >= len(parts) {
				break
			}
			if _, duplicate := values[name]; duplicate {
				break
			}
			values[name] = string(parts[index+1])
			index += 2
		}
	}
	return nil, fmt.Errorf("invalid shell environment output")
}
