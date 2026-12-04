package projectenv

import "context"

// NativeSettingsFieldsInspector inspects selected keys using only the bounded
// main-file bytes supplied by the caller. It must not expand include files.
type NativeSettingsFieldsInspector interface {
	InspectNativeSettingsFields(context.Context, Target, []byte, bool, []string) (Snapshot, error)
}
