//go:build darwin && cgo

package projectenv

/*
#cgo LDFLAGS: -framework Security
#include <Security/Authorization.h>
#include <Security/AuthorizationTags.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

static OSStatus rootyard_authorize(const char *executable, char **args) {
 AuthorizationRef authorization = NULL;
 OSStatus status = AuthorizationCreate(NULL, kAuthorizationEmptyEnvironment, kAuthorizationFlagDefaults, &authorization);
 if (status != errAuthorizationSuccess) return status;
 AuthorizationItem item = { kAuthorizationRightExecute, strlen(executable), (void *)executable, 0 };
 AuthorizationRights rights = { 1, &item };
 status = AuthorizationCopyRights(authorization, &rights, kAuthorizationEmptyEnvironment,
   kAuthorizationFlagInteractionAllowed | kAuthorizationFlagExtendRights | kAuthorizationFlagPreAuthorize, NULL);
 if (status == errAuthorizationSuccess) {
   FILE *communications = NULL;
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"
   status = AuthorizationExecuteWithPrivileges(authorization, executable, kAuthorizationFlagDefaults, args, &communications);
#pragma clang diagnostic pop
   if (status == errAuthorizationSuccess) {
     char line[128]; int completed = 0;
     while (communications && fgets(line, sizeof(line), communications)) {
       if (strcmp(line, "ROOTYARD_HELPER_EXIT 0\n") == 0) completed = 1;
     }
     if (communications) fclose(communications);
     if (!completed) status = errAuthorizationToolExecuteFailure;
   }
 }
 AuthorizationFree(authorization, kAuthorizationFlagDefaults);
 return status;
}
*/
import "C"

import (
	"context"
	"fmt"
	"unsafe"
)

func launchPrivilegedHelper(ctx context.Context, executable string, args []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	binary := C.CString(executable)
	defer C.free(unsafe.Pointer(binary))
	memory := C.calloc(C.size_t(len(args)+1), C.size_t(unsafe.Sizeof(uintptr(0))))
	if memory == nil {
		return fmt.Errorf("allocate authorization argv")
	}
	defer C.free(memory)
	argv := unsafe.Slice((**C.char)(memory), len(args)+1)
	for i, arg := range args {
		argv[i] = C.CString(arg)
		defer C.free(unsafe.Pointer(argv[i]))
	}
	status := C.rootyard_authorize(binary, (**C.char)(memory))
	if status == C.errAuthorizationCanceled || status == C.errAuthorizationDenied {
		return newError(ErrAuthorizationDenied, "system authorization denied", "")
	}
	if status != C.errAuthorizationSuccess {
		return fmt.Errorf("Security.framework authorization failed: %d", int(status))
	}
	return nil
}
