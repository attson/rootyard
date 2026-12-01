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
static int rootyard_read_acl_safe(acl_t acl) {
 acl_entry_t entry = NULL;
 int next = ACL_FIRST_ENTRY;
 for (;;) {
  errno = 0;
  if (acl_get_entry(acl, next, &entry) != 0) return errno == ENOENT || errno == EINVAL ? 0 : errno;
  if (!entry) return 0;
  next = ACL_NEXT_ENTRY;
  acl_tag_t tag;
  if (acl_get_tag_type(entry, &tag) != 0) return errno;
  if (tag == ACL_EXTENDED_DENY) continue;
  if (tag != ACL_EXTENDED_ALLOW) return EACCES;
  acl_permset_mask_t mask;
  if (acl_get_permset_mask_np(entry, &mask) != 0) return errno;
  acl_permset_mask_t read = ACL_READ_DATA | ACL_EXECUTE | ACL_READ_ATTRIBUTES |
      ACL_READ_EXTATTRIBUTES | ACL_READ_SECURITY | ACL_SYNCHRONIZE;
  if (mask & ~read) return EACCES;
 }
}
static int rootyard_validate_acl(int fd) {
 acl_t acl = acl_get_fd_np(fd, ACL_TYPE_EXTENDED);
 if (!acl) return errno == ENOENT ? 0 : errno;
 int failure = rootyard_read_acl_safe(acl);
 acl_free(acl);
 return failure;
}
static int rootyard_copy_read_acl(int source, int destination) {
 acl_t acl = acl_get_fd_np(source, ACL_TYPE_EXTENDED);
 if (!acl) return errno == ENOENT ? rootyard_clear_acl(destination) : errno;
 int failure = rootyard_read_acl_safe(acl);
 if (!failure && acl_set_fd_np(destination, acl, ACL_TYPE_EXTENDED) != 0) failure = errno;
 acl_free(acl);
 return failure;
}
static int rootyard_acl_state(int fd, char **text, ssize_t *length, int *safe) {
 *text = NULL;
 *length = 0;
 *safe = 0;
 acl_t acl = acl_get_fd_np(fd, ACL_TYPE_EXTENDED);
 if (!acl) {
  if (errno == ENOENT) { *safe = 1; return 0; }
  return errno;
 }
 *safe = rootyard_read_acl_safe(acl) == 0;
 *text = acl_to_text(acl, length);
 int failure = *text ? 0 : errno;
 acl_free(acl);
 return failure;
}
*/
import "C"
import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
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

func copyPrivilegedReadACL(source, destination *os.File) error {
	if code := C.rootyard_copy_read_acl(C.int(source.Fd()), C.int(destination.Fd())); code != 0 {
		return syscall.Errno(code)
	}
	return nil
}

func readSystemACL(file *os.File) ([]byte, bool, error) {
	var text *C.char
	var length C.ssize_t
	var safe C.int
	if code := C.rootyard_acl_state(C.int(file.Fd()), &text, &length, &safe); code != 0 {
		return nil, false, syscall.Errno(code)
	}
	if text == nil {
		return nil, safe != 0, nil
	}
	defer C.acl_free(unsafe.Pointer(text))
	if length < 0 || length > 1<<20 {
		return nil, false, fmt.Errorf("system ACL exceeds inspection limit")
	}
	return C.GoBytes(unsafe.Pointer(text), C.int(length)), safe != 0, nil
}
