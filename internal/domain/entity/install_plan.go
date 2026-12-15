package entity

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"text/template"
)

// InstallOpKind identifies a typed installation operation executed by the
// generic installer. Kinds are intentionally constrained to a fixed set: the
// catalog must not express arbitrary scripting.
type InstallOpKind string

// Supported install operation kinds.
const (
	// OpExtract extracts files matching From from the archive being installed
	// into the To destination under the target tree.
	OpExtract InstallOpKind = "extract"
	// OpCreateDir creates a directory under the target tree.
	OpCreateDir InstallOpKind = "create_dir"
	// OpMakeExecutable grants execute permission to a regular file beneath the target.
	OpMakeExecutable InstallOpKind = "make_executable"
	// OpCopy copies a file or directory within the target tree.
	OpCopy InstallOpKind = "copy"
	// OpMove moves a file or directory within the target tree.
	OpMove InstallOpKind = "move"
	// OpDelete deletes a file or directory from the target tree.
	OpDelete InstallOpKind = "delete"
	// OpPatch patches a text/config file (e.g. liblist.gam, plugins.ini).
	OpPatch InstallOpKind = "patch"
)

// PatchAction identifies the strategy of a patch operation.
type PatchAction string

// Supported patch actions.
const (
	// PatchAppendUnique appends Value lines that are not already present in
	// the patched file.
	PatchAppendUnique PatchAction = "append_unique"
	// PatchReplaceOrAdd replaces the line of Key with "Key Value", appending
	// it at the end of the file when Key is absent.
	PatchReplaceOrAdd PatchAction = "replace_or_add"
)

// InstallOp is a single typed operation of an InstallPlan. Only the fields
// relevant to the operation kind are used; the rest must stay empty.
type InstallOp struct {
	// Kind is the operation type: extract, create_dir, copy, move, delete,
	// make_executable or patch.
	Kind InstallOpKind `json:"op" yaml:"op"`
	// OS restricts the operation to one target OS (linux/win32); empty means
	// the operation runs for every target OS.
	OS OS `json:"os,omitempty" yaml:"os,omitempty"`

	// From is the source of an extract/copy/move operation: an archive-internal
	// glob for extract, a target-tree path for copy/move.
	From string `json:"from,omitempty" yaml:"from,omitempty"`
	// To is the destination of an extract/copy/move operation. A trailing "/"
	// marks a directory destination for extract.
	To string `json:"to,omitempty" yaml:"to,omitempty"`

	// Path is the directory to create, the file/directory to delete, or the
	// regular file to make executable.
	Path string `json:"path,omitempty" yaml:"path,omitempty"`

	// File is the config file patched by a patch operation.
	File string `json:"file,omitempty" yaml:"file,omitempty"`
	// Action is the patch strategy: append_unique or replace_or_add.
	Action PatchAction `json:"action,omitempty" yaml:"action,omitempty"`
	// Key is the config key replaced by replace_or_add patches.
	Key string `json:"key,omitempty" yaml:"key,omitempty"`
	// Value is the value applied by a patch operation.
	Value string `json:"value,omitempty" yaml:"value,omitempty"`
}

// InstallPlan is the ordered list of typed operations a generic installer
// executes to assemble a component into the target tree. The catalog declares
// it per component; installation runs serially in exactly this order.
type InstallPlan []InstallOp

// IsEmpty reports whether the plan carries no operations.
func (p InstallPlan) IsEmpty() bool { return len(p) == 0 }

// HasOps reports whether the plan contains at least one operation of one of
// the given kinds.
func (p InstallPlan) HasOps(kinds ...InstallOpKind) bool {
	for _, op := range p {
		for _, k := range kinds {
			if op.Kind == k {
				return true
			}
		}
	}
	return false
}

// HasNonPatchOps reports whether the plan performs filesystem operations other
// than config patching (extract, create_dir, copy, move, delete).
func (p InstallPlan) HasNonPatchOps() bool {
	for _, op := range p {
		if op.Kind != OpPatch {
			return true
		}
	}
	return false
}

// Validate returns an actionable error when the plan contains invalid
// operations: unknown kinds, missing required fields, unknown patch actions or
// malformed templates. It is called at catalog load time so a broken catalog
// fails fast before any download happens.
func (p InstallPlan) Validate() error {
	for i, op := range p {
		if err := op.validate(); err != nil {
			return fmt.Errorf("install op #%d (%s): %w", i, op.Kind, err)
		}
	}
	return nil
}

func (op InstallOp) validate() error {
	switch op.Kind {
	case OpExtract:
		if op.From == "" {
			return errors.New("extract requires from")
		}
		if op.To == "" {
			return errors.New("extract requires to")
		}
		if _, err := filepath.Match(op.From, ""); err != nil {
			return fmt.Errorf("extract from %q is not a valid glob: %w", op.From, err)
		}
		if err := validateTemplate(op.From); err != nil {
			return err
		}
		if err := validateTemplate(op.To); err != nil {
			return err
		}
	case OpCreateDir, OpMakeExecutable:
		if op.Path == "" {
			return fmt.Errorf("%s requires path", op.Kind)
		}
		if err := validateTemplate(op.Path); err != nil {
			return err
		}
	case OpCopy, OpMove:
		if op.From == "" {
			return fmt.Errorf("%s requires from", op.Kind)
		}
		if op.To == "" {
			return fmt.Errorf("%s requires to", op.Kind)
		}
		if err := validateTemplate(op.From); err != nil {
			return err
		}
		if err := validateTemplate(op.To); err != nil {
			return err
		}
	case OpDelete:
		if op.Path == "" {
			return errors.New("delete requires path")
		}
		if err := validateTemplate(op.Path); err != nil {
			return err
		}
	case OpPatch:
		if op.File == "" {
			return errors.New("patch requires file")
		}
		if op.Value == "" {
			return errors.New("patch requires value")
		}
		switch op.Action {
		case PatchAppendUnique:
		case PatchReplaceOrAdd:
			if op.Key == "" {
				return errors.New("replace_or_add patch requires key")
			}
		default:
			return fmt.Errorf("unknown patch action %q (supported: append_unique, replace_or_add)", op.Action)
		}
		if err := validateTemplate(op.File); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unknown install op %q (supported: extract, create_dir, copy, move, delete, make_executable, patch)", op.Kind)
	}
	if op.OS != "" && op.OS != OSLinux && op.OS != OSWin32 {
		return fmt.Errorf("invalid target os %q (supported: linux, win32)", op.OS)
	}
	return nil
}

// validateTemplate parses expr as a Go template when it contains template
// markers; plain paths always pass.
func validateTemplate(expr string) error {
	if !strings.Contains(expr, "{{") {
		return nil
	}
	if _, err := template.New("path").Parse(expr); err != nil {
		return fmt.Errorf("invalid template %q: %w", expr, err)
	}
	return nil
}

// InstallContext carries the target environment and the archive being
// installed. Extract operations read files from ArchivePath; every rendered
// path is resolved under Build.TargetDir.
type InstallContext struct {
	Build       BuildContext
	ArchivePath string
}
