package projectenv

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

type privilegedOutcome struct {
	PublicationStarted   bool   `json:"publicationStarted"`
	CompensationComplete bool   `json:"compensationComplete"`
	RecoveryPath         string `json:"recoveryPath,omitempty"`
}

type privilegedFailure struct {
	Outcome privilegedOutcome
	Err     error
}

func (e *privilegedFailure) Error() string { return e.Err.Error() }
func (e *privilegedFailure) Unwrap() error { return e.Err }

type privilegedMove struct {
	source, destination, fingerprint string
	identity                         os.FileInfo
	// Private inputs/manifests have no native security guard. A native move
	// with an empty fingerprint is unknown state and cannot be undone.
	nativeState         bool
	securityFingerprint string
}

type privilegedTransaction struct {
	roots         privilegedRoots
	request       PrivilegedRequest
	beforeCapture func(string)
	scratch       *os.File
	moves         []privilegedMove
	created       []string
	outcome       privilegedOutcome
}

func (x *privilegedTransaction) nativeStatePath(path string) bool {
	if x.roots.nativeDestination(path) || path == filepath.Dir(x.roots.Native) {
		return true
	}
	for _, op := range x.request.Operations {
		if x.roots.nativeDestination(op.Destination) || op.Destination == filepath.Dir(x.roots.Native) {
			if path == op.Archive || (op.RestoreSource != "" && path == op.Source) {
				return true
			}
		}
	}
	return false
}

// Capturing an untrusted leaf is not publication: move it into an administrator
// private directory first, then validate the exact object that was moved. Only
// independent copies in that directory can subsequently become native state.
func (x *privilegedTransaction) move(source, destination string) error {
	var fingerprint string
	if PathContains(x.scratch.Name(), source) {
		var err error
		fingerprint, err = privilegedFingerprint(context.Background(), source)
		if err != nil {
			return err
		}
	}
	var guardErr error
	renameErr := privilegedRename(source, destination, func() {
		index := len(x.moves)
		x.moves = append(x.moves, privilegedMove{source: source, destination: destination, fingerprint: fingerprint,
			nativeState: x.nativeStatePath(source) || x.nativeStatePath(destination)})
		if x.roots.nativeDestination(source) || x.roots.nativeDestination(destination) || source == filepath.Dir(x.roots.Native) {
			x.outcome.PublicationStarted = true
		}
		x.moves[index].identity, guardErr = os.Lstat(destination)
		if guardErr == nil && fingerprint == "" {
			// Captured input may have changed before rename. Guard the actual
			// captured object so a stale request can safely return it unchanged.
			x.moves[index].fingerprint, guardErr = privilegedFingerprint(context.Background(), destination)
		}
		if guardErr == nil && x.moves[index].nativeState {
			// Capture metadata on the actual moved object before a subsequent
			// durability/finish failure can enter compensation.
			x.moves[index].securityFingerprint, guardErr = systemSecurityFingerprint(context.Background(), destination)
		}
	})
	return errors.Join(renameErr, guardErr)
}

func (x *privilegedTransaction) capture(ctx context.Context, source, name, expected string) (string, error) {
	if x.beforeCapture != nil {
		x.beforeCapture(source)
	}
	path := filepath.Join(x.scratch.Name(), name)
	if err := x.move(source, path); err != nil {
		return "", err
	}
	fp, err := privilegedFingerprint(ctx, path)
	if err != nil {
		return "", err
	}
	x.moves[len(x.moves)-1].fingerprint = fp
	if fp != expected {
		return "", newError(ErrStalePlan, "captured object changed after verification", source)
	}
	return path, nil
}

func (x *privilegedTransaction) compensate() error {
	for i := len(x.moves) - 1; i >= 0; i-- {
		m := x.moves[i]
		if _, err := os.Lstat(m.source); !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("compensation destination is not absent: %s", m.source)
		}
		// Re-capture before checking: the inverse never publishes a leaf that
		// could have been replaced between a path fingerprint and its rename.
		captured := filepath.Join(x.scratch.Name(), fmt.Sprintf("undo-%d", i))
		if err := privilegedRename(m.destination, captured, nil); err != nil {
			return err
		}
		info, err := os.Lstat(captured)
		if err == nil && (m.identity == nil || !os.SameFile(m.identity, info)) {
			err = newError(ErrStalePlan, "published identity changed; compensation refused", m.destination)
		}
		if err == nil && m.fingerprint == "" {
			err = newError(ErrStalePlan, "published state is unknown; compensation refused", m.destination)
		}
		if err == nil {
			var fp string
			fp, err = privilegedFingerprint(context.Background(), captured)
			if err == nil && fp != m.fingerprint {
				err = newError(ErrStalePlan, "published state changed; compensation refused", m.destination)
			}
		}
		if err == nil && m.nativeState {
			var fp string
			fp, err = systemSecurityFingerprint(context.Background(), captured)
			if err == nil && (m.securityFingerprint == "" || fp != m.securityFingerprint) {
				err = newError(ErrStalePlan, "published security metadata changed; compensation refused", m.destination)
			}
		}
		if err != nil {
			return errors.Join(err, privilegedRename(captured, m.destination, nil))
		}
		if err := privilegedRename(captured, m.source, nil); err != nil {
			return errors.Join(err, privilegedRename(captured, m.destination, nil))
		}
	}
	for i := len(x.created) - 1; i >= 0; i-- {
		parent, err := openTransactionDir(filepath.Dir(x.created[i]), false)
		if err != nil {
			return err
		}
		err = transactionRemove(parent, filepath.Base(x.created[i]), true)
		if err == nil {
			err = syncTransactionDir(parent)
		}
		parent.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func (x *privilegedTransaction) apply(ctx context.Context, finish func() error) (err error) {
	if err := validatePrivilegedRequest(ctx, x.roots, x.request); err != nil {
		return &privilegedFailure{Err: err}
	}
	anchor, err := openTransactionDir(filepath.Dir(filepath.Dir(x.roots.Native)), false)
	if err != nil {
		return &privilegedFailure{Err: err}
	}
	defer anchor.Close()
	if err := validatePrivilegedAnchor(anchor); err != nil {
		return &privilegedFailure{Err: err}
	}
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return &privilegedFailure{Err: err}
	}
	name := ".rootyard-transaction-" + hex.EncodeToString(nonce)
	if err := makePrivilegedDirectory(anchor, name, false); err != nil {
		return &privilegedFailure{Err: err}
	}
	x.scratch, err = openSkillChild(anchor, name, true)
	if err != nil {
		return &privilegedFailure{Err: err}
	}
	defer x.scratch.Close()
	defer func() {
		if err != nil {
			if restoreErr := x.compensate(); restoreErr != nil {
				x.outcome.RecoveryPath = x.scratch.Name()
				err = errors.Join(err, fmt.Errorf("compensate system transaction: %w", restoreErr))
			} else {
				x.outcome.CompensationComplete = true
			}
		}
		if err == nil || x.outcome.CompensationComplete {
			if removeErr := removeTransactionEntry(anchor, name); removeErr != nil {
				x.outcome.RecoveryPath = x.scratch.Name()
				err = errors.Join(err, removeErr)
			}
		}
		if err != nil {
			err = &privilegedFailure{Outcome: x.outcome, Err: err}
		}
	}()
	for i, op := range x.request.Operations {
		if err := ctx.Err(); err != nil {
			return err
		}
		snapshot := ""
		if op.Source != "" {
			input, err := x.capture(ctx, op.Source, fmt.Sprintf("input-%d", i), op.SourceFingerprint)
			if err != nil {
				return err
			}
			info, err := os.Lstat(input)
			if err != nil {
				return err
			}
			native := op.Destination == x.roots.Native
			if (native && !info.IsDir()) || (!native && !info.Mode().IsRegular()) {
				return newError(ErrStalePlan, "captured source has invalid type", op.Source)
			}
			if native {
				if err := validatePrivilegedNativeSource(ctx, input, x.request.Skills, op.RestoreSource != ""); err != nil {
					return err
				}
			}
			snapshot = filepath.Join(x.scratch.Name(), fmt.Sprintf("publish-%d", i))
			if err := copyTransactionEntry(ctx, x.scratch, filepath.Base(input), x.scratch, filepath.Base(snapshot)); err != nil {
				return err
			}
			if fp, err := privilegedFingerprint(ctx, snapshot); err != nil || fp != op.SourceFingerprint {
				return errors.Join(err, newError(ErrStalePlan, "protected copy differs from displayed source", op.Source))
			}
			if native {
				if err := validatePrivilegedNativeSource(ctx, snapshot, x.request.Skills, op.RestoreSource != ""); err != nil {
					return err
				}
				if err := securePrivilegedTree(ctx, x.scratch, filepath.Base(snapshot)); err != nil {
					return err
				}
			} else if x.roots.nativeFile(op.Destination) {
				if err := validateCapturedSettings(ctx, snapshot); err != nil {
					return err
				}
				if err := securePrivilegedSettingsFile(ctx, x.scratch, filepath.Base(snapshot)); err != nil {
					return err
				}
			} else if err := copyPrivilegedFileSecurity(x.scratch, filepath.Base(input), filepath.Base(snapshot)); err != nil {
				return err
			}
			if op.RestoreSource != "" {
				// Validate administrator control and preserve reader policy from
				// the actual captured original. Retain the independent verified
				// copy as the archive, then restore the original object itself,
				// including its raw links without ever following their targets.
				if err := x.preserveReadAccess(ctx, op.Destination, filepath.Base(snapshot), filepath.Base(input), true); err != nil {
					return err
				}
				if err := x.move(snapshot, op.Source); err != nil {
					return err
				}
				snapshot = input
			}
		}
		expected := op.ExpectedFingerprint
		if op.Destination == filepath.Dir(x.roots.Native) {
			dir, err := openTransactionDir(op.Destination, false)
			if err != nil {
				return err
			}
			entries, readErr := dir.ReadDir(1)
			dir.Close()
			if len(entries) != 0 || (readErr != nil && !errors.Is(readErr, io.EOF)) {
				return newError(ErrStalePlan, "native parent is no longer empty", op.Destination)
			}
			expected, err = privilegedFingerprint(ctx, op.Destination)
			if err != nil {
				return err
			}
		}
		if expected != "missing" {
			previous, err := x.capture(ctx, op.Destination, fmt.Sprintf("previous-%d", i), expected)
			if err != nil {
				return err
			}
			if x.roots.nativeDestination(op.Destination) {
				if fp, err := systemSecurityFingerprint(ctx, previous); err != nil || fp != op.ExpectedSecurityFingerprint {
					return errors.Join(err, newError(ErrStalePlan, "captured native security policy changed", op.Destination))
				}
			}
			if snapshot != "" && x.roots.nativeDestination(op.Destination) && op.RestoreSource == "" {
				if err := x.preserveReadAccess(ctx, op.Destination, filepath.Base(snapshot), filepath.Base(previous), false); err != nil {
					return err
				}
			}
			if err := privilegedParents(op.Archive, &x.created, 0700); err != nil {
				return err
			}
			if err := x.move(previous, op.Archive); err != nil {
				return err
			}
			x.moves[len(x.moves)-1].fingerprint = expected
		} else if fp, err := privilegedFingerprint(ctx, op.Destination); err != nil || fp != "missing" {
			return errors.Join(err, newError(ErrStalePlan, "destination appeared before publication", op.Destination))
		}
		if snapshot != "" {
			if x.roots.nativeDestination(op.Destination) {
				if op.RestoreSource == "" && expected == "missing" {
					if err := x.preserveReadAccess(ctx, op.Destination, filepath.Base(snapshot), "", false); err != nil {
						return err
					}
				}
			}
			mode := os.FileMode(0700)
			if x.roots.nativeDestination(op.Destination) {
				mode = 0755
			}
			start := len(x.created)
			if err := privilegedParents(op.Destination, &x.created, mode); err != nil {
				return err
			}
			if x.roots.nativeDestination(op.Destination) {
				for _, path := range x.created[start:] {
					if err := securePrivilegedNativeParent(path); err != nil {
						return err
					}
				}
				parent, err := openTransactionDir(filepath.Dir(op.Destination), false)
				if err != nil {
					return err
				}
				err = validatePrivilegedAnchor(parent)
				parent.Close()
				if err != nil {
					return err
				}
			}
			if err := x.move(snapshot, op.Destination); err != nil {
				return err
			}
			x.moves[len(x.moves)-1].fingerprint = op.SourceFingerprint
		}
	}
	if finish != nil {
		return finish()
	}
	return nil
}

func (x *privilegedTransaction) preserveReadAccess(ctx context.Context, native, destination, source string, recursive bool) error {
	if x.roots.nativeFile(native) {
		return preservePrivilegedFileReadAccess(ctx, x.scratch, destination, source)
	}
	return preservePrivilegedReadAccess(ctx, x.scratch, destination, source, recursive)
}
