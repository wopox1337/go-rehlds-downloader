package resolve

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

func TestHandleResolvesRequirements(t *testing.T) {
	resolver, err := entity.NewResolver([]entity.Component{
		{
			ID:   "mod",
			Name: "Mod",
			Versions: entity.ComponentVersions{
				{Version: "1.0.0"},
				{Version: "2.0.0", Dependencies: []entity.ComponentDependency{{ID: "lib"}}},
			},
		},
		{ID: "lib", Name: "Lib", Versions: entity.ComponentVersions{{Version: "3.0.0"}}},
	})
	if err != nil {
		t.Fatalf("NewResolver: %v", err)
	}
	h := NewHandler(resolver)

	res, err := h.Handle(context.Background(), Query{
		Requirements: []entity.VersionRequirement{{ID: "mod", Version: "2.0.0"}},
	})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if want := []string{"lib", "mod"}; !reflect.DeepEqual(res.Order, want) {
		t.Errorf("Order = %v, want %v", res.Order, want)
	}
	if got := res.Components["mod"].Version; got != "2.0.0" {
		t.Errorf("mod version = %q, want 2.0.0", got)
	}
	if len(res.Components["mod"].Dependencies) != 1 || res.Components["mod"].Dependencies[0].ID != "lib" {
		t.Errorf("mod dependencies = %+v", res.Components["mod"].Dependencies)
	}
}

func TestHandlePropagatesTypedFailures(t *testing.T) {
	resolver, err := entity.NewResolver([]entity.Component{testComponent(t, "rehlds")})
	if err != nil {
		t.Fatalf("NewResolver: %v", err)
	}
	h := NewHandler(resolver)

	cases := []struct {
		name string
		q    Query
		want error
	}{
		{"empty request", Query{}, entity.ErrNoComponents},
		{"unknown component", Query{Requirements: []entity.VersionRequirement{{ID: "ghost"}}}, entity.ErrUnknownComponent},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := h.Handle(context.Background(), tc.q)
			if !errors.Is(err, tc.want) {
				t.Errorf("err = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestHandleHonoursCancellation(t *testing.T) {
	resolver, err := entity.NewResolver([]entity.Component{testComponent(t, "rehlds")})
	if err != nil {
		t.Fatalf("NewResolver: %v", err)
	}
	h := NewHandler(resolver)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = h.Handle(ctx, Query{Requirements: []entity.VersionRequirement{{ID: "rehlds"}}})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

func TestHandleUnavailableResolver(t *testing.T) {
	h := NewHandler(nil)
	_, err := h.Handle(context.Background(), Query{Requirements: []entity.VersionRequirement{{ID: "rehlds"}}})
	if err == nil {
		t.Fatal("Handle with nil resolver must fail")
	}
}

func testComponent(t *testing.T, id string) entity.Component {
	t.Helper()
	return entity.Component{ID: id, Name: id}
}
