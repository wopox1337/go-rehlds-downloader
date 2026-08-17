package entity

import "testing"

func TestComponentSource_Label(t *testing.T) {
	cases := []struct {
		src  ComponentSource
		want string
	}{
		{ComponentSource{}, ""},
		{ComponentSource{OS: OSLinux}, "linux"},
		{ComponentSource{OS: OSLinux, Variant: "base"}, "linux:base"},
		{ComponentSource{Variant: "base"}, "base"},
	}
	for _, tc := range cases {
		if got := tc.src.Label(); got != tc.want {
			t.Errorf("Label() = %q, want %q", got, tc.want)
		}
	}
}

func TestSourceKeyFor(t *testing.T) {
	if got := SourceKeyFor("amxmodx", ComponentSource{OS: OSLinux, Variant: "base"}); got != "amxmodx:linux:base" {
		t.Errorf("SourceKeyFor = %q, want amxmodx:linux:base", got)
	}
	if got := SourceKeyFor("rehlds", ComponentSource{}); got != "rehlds" {
		t.Errorf("SourceKeyFor = %q, want rehlds", got)
	}
}

func TestComponentSource_RenderAssetPattern(t *testing.T) {
	cases := []struct {
		name     string
		src      ComponentSource
		targetOS OS
		want     string
	}{
		{name: "no pattern", src: ComponentSource{URL: "https://example.com/x"}, targetOS: OSLinux, want: ""},
		{name: "static pattern", src: ComponentSource{AssetPattern: "*bin*.zip"}, targetOS: OSLinux, want: "*bin*.zip"},
		{name: "source OS wins", src: ComponentSource{OS: OSWin32, AssetPattern: "*{{ .OS }}*.zip"}, targetOS: OSLinux, want: "*win32*.zip"},
		{name: "target OS fallback", src: ComponentSource{AssetPattern: "*{{ .OS }}*.zip"}, targetOS: OSLinux, want: "*linux*.zip"},
		{name: "no OS renders empty", src: ComponentSource{AssetPattern: "*{{ .OS }}*.zip"}, want: "**.zip"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.src.RenderAssetPattern(tc.targetOS)
			if err != nil {
				t.Fatalf("RenderAssetPattern: %v", err)
			}
			if got != tc.want {
				t.Errorf("RenderAssetPattern() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestComponentSource_RenderAssetPattern_InvalidTemplate(t *testing.T) {
	src := ComponentSource{AssetPattern: "*{{ .OS "}
	if _, err := src.RenderAssetPattern(OSLinux); err == nil {
		t.Fatal("expected an error for an invalid template")
	}
}

func TestComponent_ActiveSources(t *testing.T) {
	t.Run("explicit single source", func(t *testing.T) {
		c := Component{ID: "rehlds", Sources: []ComponentSource{{URL: "https://example.com/rehlds"}}}
		srcs := c.ActiveSources(OSLinux)
		if len(srcs) != 1 || srcs[0].URL != "https://example.com/rehlds" {
			t.Fatalf("ActiveSources = %v, want 1 explicit source", srcs)
		}
	})
	t.Run("no sources yields none", func(t *testing.T) {
		c := Component{ID: "x"}
		if srcs := c.ActiveSources(OSLinux); len(srcs) != 0 {
			t.Fatalf("ActiveSources = %v, want none", srcs)
		}
	})
	t.Run("filters by os", func(t *testing.T) {
		c := Component{
			ID: "amxmodx",
			Sources: []ComponentSource{
				{OS: OSLinux, Variant: "base", URL: "l1"},
				{OS: OSLinux, Variant: "cstrike", URL: "l2"},
				{OS: OSWin32, Variant: "base", URL: "l3"},
			},
		}
		linux := c.ActiveSources(OSLinux)
		if len(linux) != 2 || linux[1].URL != "l2" {
			t.Fatalf("ActiveSources(linux) = %v, want 2 linux sources", linux)
		}
		windows := c.ActiveSources(OSWin32)
		if len(windows) != 1 || windows[0].URL != "l3" {
			t.Fatalf("ActiveSources(windows) = %v, want 1 windows source", windows)
		}
		anyOS := c.ActiveSources("")
		if len(anyOS) != 3 {
			t.Fatalf("ActiveSources(\"\") = %v, want all sources", anyOS)
		}
	})
}

func TestComponent_EffectiveOS(t *testing.T) {
	c := Component{SupportedOS: []OS{OSLinux, OSWin32}}
	if got := c.EffectiveOS(OSLinux); got != OSLinux {
		t.Errorf("EffectiveOS(linux) = %q, want linux", got)
	}
	if got := c.EffectiveOS("darwin"); got != OSLinux {
		t.Errorf("EffectiveOS(darwin) = %q, want linux (first supported)", got)
	}
	if got := (Component{}).EffectiveOS("darwin"); got != "darwin" {
		t.Errorf("EffectiveOS without supported = %q, want darwin", got)
	}
}

func TestComponent_ResolveReleaseTag(t *testing.T) {
	c := Component{
		ID: "test",
		Versions: ComponentVersions{
			{Version: "1.0.0", Tag: "v1.0.0"},
			{Version: "2.0.0"},
			{Version: "3.0.0"},
		},
	}

	t.Run("empty version returns empty", func(t *testing.T) {
		if got := c.ResolveReleaseTag(""); got != "" {
			t.Errorf("ResolveReleaseTag(\"\") = %q, want empty", got)
		}
	})

	t.Run("explicit tag is used", func(t *testing.T) {
		if got := c.ResolveReleaseTag("1.0.0"); got != "v1.0.0" {
			t.Errorf("ResolveReleaseTag(1.0.0) = %q, want v1.0.0", got)
		}
	})

	t.Run("empty tag falls back to version id", func(t *testing.T) {
		if got := c.ResolveReleaseTag("2.0.0"); got != "2.0.0" {
			t.Errorf("ResolveReleaseTag(2.0.0) = %q, want 2.0.0", got)
		}
	})

	t.Run("unknown version returns the version id", func(t *testing.T) {
		if got := c.ResolveReleaseTag("9.9.9"); got != "9.9.9" {
			t.Errorf("ResolveReleaseTag(9.9.9) = %q, want 9.9.9", got)
		}
	})

	t.Run("no versions component returns version id", func(t *testing.T) {
		empty := Component{ID: "legacy"}
		if got := empty.ResolveReleaseTag("1.0"); got != "1.0" {
			t.Errorf("ResolveReleaseTag(1.0) = %q, want 1.0", got)
		}
	})
}
