package entity

import (
	"strings"
	"testing"
)

func TestInstallPlan_Validate_Valid(t *testing.T) {
	cases := []InstallPlan{
		{},
		{{Kind: OpExtract, From: "bin/linux32/*", To: "./"}},
		{{Kind: OpExtract, From: "bin/linux32/*", To: "{{ .GameDir }}/"}},
		{{Kind: OpCreateDir, Path: "{{ .GameDir }}/addons"}},
		{{Kind: OpCopy, From: "a/b.so", To: "{{ .GameDir }}/b.so"}},
		{{Kind: OpMove, From: "{{ .GameDir }}/a.cfg", To: "{{ .GameDir }}/b.cfg"}},
		{{Kind: OpDelete, Path: "{{ .GameDir }}/stale.cfg"}},
		{{Kind: OpPatch, File: "{{ .GameDir }}/liblist.gam", Action: PatchAppendUnique, Value: "linux addons/x.so"}},
		{{Kind: OpPatch, File: "liblist.gam", Action: PatchReplaceOrAdd, Key: "gamedll_linux", Value: "addons/x.so"}},
		{{Kind: OpExtract, OS: OSLinux, From: "a/*", To: "./"}},
	}
	for i, plan := range cases {
		if err := plan.Validate(); err != nil {
			t.Errorf("case %d: unexpected error: %v", i, err)
		}
	}
}

func TestInstallPlan_Validate_Invalid(t *testing.T) {
	cases := []struct {
		name string
		plan InstallPlan
		want string
	}{
		{name: "unknown op", plan: InstallPlan{{Kind: "rm-rf"}}, want: "unknown install op"},
		{name: "extract missing from", plan: InstallPlan{{Kind: OpExtract, To: "./"}}, want: "extract requires from"},
		{name: "extract missing to", plan: InstallPlan{{Kind: OpExtract, From: "a/*"}}, want: "extract requires to"},
		{name: "extract bad glob", plan: InstallPlan{{Kind: OpExtract, From: "a/[", To: "./"}}, want: "not a valid glob"},
		{name: "extract bad template", plan: InstallPlan{{Kind: OpExtract, From: "a/*", To: "{{ .GameDir "}}, want: "invalid template"},
		{name: "create_dir missing path", plan: InstallPlan{{Kind: OpCreateDir}}, want: "create_dir requires path"},
		{name: "copy missing from", plan: InstallPlan{{Kind: OpCopy, To: "b"}}, want: "copy requires from"},
		{name: "move missing to", plan: InstallPlan{{Kind: OpMove, From: "a"}}, want: "move requires to"},
		{name: "delete missing path", plan: InstallPlan{{Kind: OpDelete}}, want: "delete requires path"},
		{name: "patch missing file", plan: InstallPlan{{Kind: OpPatch, Action: PatchAppendUnique, Value: "x"}}, want: "patch requires file"},
		{name: "patch missing value", plan: InstallPlan{{Kind: OpPatch, File: "f", Action: PatchAppendUnique}}, want: "patch requires value"},
		{name: "patch unknown action", plan: InstallPlan{{Kind: OpPatch, File: "f", Action: "upsert", Value: "x"}}, want: "unknown patch action"},
		{name: "replace_or_add missing key", plan: InstallPlan{{Kind: OpPatch, File: "f", Action: PatchReplaceOrAdd, Value: "x"}}, want: "replace_or_add patch requires key"},
		{name: "invalid os filter", plan: InstallPlan{{Kind: OpExtract, OS: "darwin", From: "a/*", To: "./"}}, want: "invalid target os"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.plan.Validate()
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.want)
			}
			if got := err.Error(); !strings.Contains(got, tc.want) {
				t.Errorf("error = %q, want it to contain %q", got, tc.want)
			}
		})
	}
}

func TestInstallPlan_Helpers(t *testing.T) {
	empty := InstallPlan{}
	if !empty.IsEmpty() {
		t.Error("empty plan must be IsEmpty")
	}
	nonEmpty := InstallPlan{{Kind: OpPatch}}
	if nonEmpty.IsEmpty() {
		t.Error("plan with ops must not be IsEmpty")
	}
	plan := InstallPlan{
		{Kind: OpExtract},
		{Kind: OpPatch},
	}
	if !plan.HasOps(OpPatch) {
		t.Error("HasOps(OpPatch) = false, want true")
	}
	if plan.HasOps(OpDelete) {
		t.Error("HasOps(OpDelete) = true, want false")
	}
	if !plan.HasOps(OpExtract, OpDelete) {
		t.Error("HasOps(OpExtract, OpDelete) = false, want true")
	}
	if !plan.HasNonPatchOps() {
		t.Error("HasNonPatchOps = false, want true (extract present)")
	}
	patchOnly := InstallPlan{{Kind: OpPatch}, {Kind: OpPatch}}
	if patchOnly.HasNonPatchOps() {
		t.Error("HasNonPatchOps = true for a patch-only plan, want false")
	}
}
