//go:build linux

package projectenv

import (
	"golang.org/x/sys/unix"
	"os"
)

func transactionRenameBetween(from *os.File, source string, to *os.File, destination string) error {
	return unix.Renameat2(int(from.Fd()), source, int(to.Fd()), destination, unix.RENAME_NOREPLACE)
}
