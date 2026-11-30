package main

import (
	"context"
	"fmt"
	"io"
	"rootyard/internal/projectenv"
)

func runSystemHelper(args []string, stdout, stderr io.Writer) int {
	// No optional flags, shell command, environment override, or general-purpose
	// file operation is accepted by the elevated entry point.
	if len(args) != 4 || args[0] != "--request" || args[2] != "--nonce" {
		fmt.Fprintln(stderr, "invalid system-helper arguments")
		return 2
	}
	if err := projectenv.RunSystemHelper(context.Background(), args[1], args[3]); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintln(stdout, "ROOTYARD_HELPER_EXIT 0")
	return 0
}
