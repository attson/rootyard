package main

import (
	"bytes"
	"testing"
)

func TestSystemHelperRejectsCommandAndUnknownArguments(t *testing.T) {
	for _, args := range [][]string{{"--command", "touch /etc/unsafe"}, {"--request", "/tmp/unused", "--nonce", "bad", "--command", "anything"}, {}} {
		var out, err bytes.Buffer
		handled, code := dispatchTopLevel(append([]string{"rootyard", "system-helper"}, args...), nil, &out, &err)
		if !handled || code != 2 || out.Len() != 0 {
			t.Fatalf("dispatch = %v %d %q", handled, code, out.String())
		}
	}
}
