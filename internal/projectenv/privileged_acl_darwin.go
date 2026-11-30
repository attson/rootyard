//go:build darwin && cgo

package projectenv

/*
#include <sys/acl.h>
#include <errno.h>
static int rootyard_clear_acl(int fd) {
 acl_t acl = acl_init(0);
 if (!acl) return errno;
 int result = acl_set_fd_np(fd, acl, ACL_TYPE_EXTENDED);
 int failure = result == 0 ? 0 : errno;
 acl_free(acl);
 return failure;
}
static int rootyard_validate_acl(int fd) {
 acl_t acl = acl_get_fd_np(fd, ACL_TYPE_EXTENDED);
 if (!acl) return errno == ENOENT ? 0 : errno;
 acl_entry_t entry = NULL;
 errno = 0;
 int result = acl_get_entry(acl, ACL_FIRST_ENTRY, &entry);
 int failure = entry != NULL ? EACCES : 0;
 if (result < 0 && errno != ENOENT && errno != EINVAL) failure = errno;
 acl_free(acl);
 return failure;
}
*/
import "C"
import (
	"os"
	"syscall"
)

func clearPrivilegedACL(file *os.File) error {
	if code := C.rootyard_clear_acl(C.int(file.Fd())); code != 0 {
		return syscall.Errno(code)
	}
	return nil
}

func validatePrivilegedACL(file *os.File) error {
	if code := C.rootyard_validate_acl(C.int(file.Fd())); code != 0 {
		return syscall.Errno(code)
	}
	return nil
}
