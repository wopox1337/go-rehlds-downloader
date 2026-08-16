package entity

import (
	"strings"
	"testing"
)

func TestComponentVersionsValidateNilKeepsLatestOnly(t *testing.T) {
	var versions ComponentVersions
	if err := versions.Validate(); err != nil {
		t.Fatalf("nil versions must validate: %v", err)
	}
}

func TestComponentVersionsValidateRejectsExplicitEmptyList(t *testing.T) {
	versions := ComponentVersions{}
	err := versions.Validate()
	if err == nil {
		t.Fatal("expected an error for an explicit empty versions list")
	}
	if !strings.Contains(err.Error(), "empty versions list") {
		t.Errorf("err = %q, want a hint about the empty versions list", err)
	}
}

func TestComponentVersionsValidate(t *testing.T) {
	valid := ComponentVersions{{
		Version: "1.0.0",
		Name:    "Stable",
		Dependencies: []ComponentDependency{
			{ID: "metamod_r", Constraint: "^2.0.0"},
			{ID: "reapi", Constraint: ">=1.3.0, <2.0.0", Optional: true},
		},
		Yanked:       false,
		YankedReason: "",
		Description:  "first stable line",
	}, {
		Version:      "2.0.0",
		Yanked:       true,
		YankedReason: "broken builds; use 1.0.0",
	}}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid versions rejected: %v", err)
	}
}

func TestComponentVersionsValidateAllowsBlankConstraint(t *testing.T) {
	// A constraint is a free-form reference; an empty string matches every
	// version and must stay valid at load time.
	versions := ComponentVersions{{
		Version:      "1.0.0",
		Dependencies: []ComponentDependency{{ID: "metamod_r"}},
	}}
	if err := versions.Validate(); err != nil {
		t.Fatalf("blank constraint rejected: %v", err)
	}
}

func TestComponentVersionsValidateRejectsEmptyVersionID(t *testing.T) {
	versions := ComponentVersions{{Version: "  "}}
	err := versions.Validate()
	if err == nil {
		t.Fatal("expected an error for a blank version id")
	}
	if !strings.Contains(err.Error(), "empty version id") {
		t.Errorf("err = %q, want empty version id error", err)
	}
}

func TestComponentVersionsValidateRejectsDuplicateVersions(t *testing.T) {
	versions := ComponentVersions{
		{Version: "1.0.0"},
		{Version: "1.0.0"},
	}
	err := versions.Validate()
	if err == nil {
		t.Fatal("expected an error for duplicate version ids")
	}
	if !strings.Contains(err.Error(), `duplicate version id "1.0.0"`) {
		t.Errorf("err = %q, want duplicate version error", err)
	}
}

func TestComponentVersionsValidateRejectsEmptyDependencyID(t *testing.T) {
	versions := ComponentVersions{{
		Version:      "1.0.0",
		Dependencies: []ComponentDependency{{ID: "  "}},
	}}
	err := versions.Validate()
	if err == nil {
		t.Fatal("expected an error for a dependency without an id")
	}
	if !strings.Contains(err.Error(), "dependency without an id") {
		t.Errorf("err = %q, want dependency id error", err)
	}
}

func TestComponentVersionsValidateRejectsDuplicateDependencies(t *testing.T) {
	versions := ComponentVersions{{
		Version: "1.0.0",
		Dependencies: []ComponentDependency{
			{ID: "metamod_r"},
			{ID: "metamod_r"},
		},
	}}
	err := versions.Validate()
	if err == nil {
		t.Fatal("expected an error for duplicate dependencies")
	}
	if !strings.Contains(err.Error(), `duplicate dependency "metamod_r"`) {
		t.Errorf("err = %q, want duplicate dependency error", err)
	}
}
