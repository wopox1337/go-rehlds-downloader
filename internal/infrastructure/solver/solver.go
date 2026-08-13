package solver

import (
	"fmt"

	semver "github.com/Masterminds/semver/v3"
)

// SelectedComponent represents a chosen component and associated metadata used for
// dependency resolution.
type SelectedComponent struct {
	ID        string            // component id
	Version   string            // selected version (semantic)
	Requires  map[string]string // map[componentID]versionConstraint
	Conflicts []string          // list of componentIDs that conflict with this one
}

// ValidationError describes a problem found during validation.
type ValidationError struct {
	Component string
	Message   string
}

// Validate checks the selection for missing required components, version mismatches
// according to semver constraints, and conflicts. Returns a slice of ValidationError.
func Validate(selection map[string]SelectedComponent) []ValidationError {
	var out []ValidationError

	// build quick map of versions
	versions := make(map[string]string)
	for id, sc := range selection {
		versions[id] = sc.Version
	}

	for id, sc := range selection {
		// check requires
		for reqID, constraintStr := range sc.Requires {
			selVer, ok := versions[reqID]
			if !ok {
				out = append(out, ValidationError{Component: id, Message: fmt.Sprintf("requires %s %s but it's not selected", reqID, constraintStr)})
				continue
			}
			if constraintStr == "" {
				continue
			}
			c, err := semver.NewConstraint(constraintStr)
			if err != nil {
				out = append(out, ValidationError{Component: id, Message: fmt.Sprintf("invalid version constraint for requirement %s: %v", reqID, err)})
				continue
			}
			v, err := semver.NewVersion(selVer)
			if err != nil {
				out = append(out, ValidationError{Component: id, Message: fmt.Sprintf("selected version for %s is not a valid semver: %v", reqID, err)})
				continue
			}
			if !c.Check(v) {
				out = append(out, ValidationError{Component: id, Message: fmt.Sprintf("requires %s %s, but %s selected", reqID, constraintStr, selVer)})
			}
		}

		// check conflicts
		for _, conflict := range sc.Conflicts {
			if _, present := versions[conflict]; present {
				out = append(out, ValidationError{Component: id, Message: fmt.Sprintf("conflicts with %s", conflict)})
			}
		}
	}

	return out
}
