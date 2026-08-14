package entity

import "testing"

func TestRelease_PrimaryAsset(t *testing.T) {
	release := Release{
		TagName: "3.15.0.896",
		Assets: []Asset{
			{Name: "rehlds-bin-3.15.0.896.zip", Size: 100},
			{Name: "rehlds-bin-3.15.0.896.zip.asc", Size: 1},
			{Name: "rehlds-dbg-3.15.0.896.7z", Size: 200},
		},
	}

	asset, ok := release.PrimaryAsset()
	if !ok {
		t.Fatal("expected primary asset")
	}
	if asset.Name != "rehlds-bin-3.15.0.896.zip" {
		t.Fatalf("unexpected asset: %s", asset.Name)
	}
}

func TestRelease_PrimaryAsset_AlternateNaming(t *testing.T) {
	cases := []struct {
		name  string
		asset string
	}{
		{name: "resemiclip", asset: "resemiclip-2.4.3.zip"},
		{name: "reunion", asset: "reunion-0.2.0.25.zip"},
		{name: "rechecker", asset: "rechecker_2_7.zip"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			release := Release{
				TagName: "latest",
				Assets: []Asset{
					{Name: tc.asset, Size: 100},
					{Name: tc.asset + ".asc", Size: 1},
				},
			}
			asset, ok := release.PrimaryAsset()
			if !ok {
				t.Fatal("expected primary asset")
			}
			if asset.Name != tc.asset {
				t.Fatalf("unexpected asset: %s", asset.Name)
			}
		})
	}
}

func TestRelease_PrimaryAsset_NotFound(t *testing.T) {
	release := Release{
		Assets: []Asset{{Name: "readme.txt", Size: 10}},
	}
	if _, ok := release.PrimaryAsset(); ok {
		t.Fatal("expected no primary asset")
	}
}

func TestRelease_SelectAsset_GlobMatch(t *testing.T) {
	release := Release{
		TagName: "latest",
		Assets: []Asset{
			{Name: "metamod-linux-1.4.zip", Size: 100},
			{Name: "metamod-win32-1.4.zip", Size: 200},
			{Name: "metamod-1.4.zip.asc", Size: 1},
		},
	}
	asset, ok := release.SelectAsset("*linux*.zip")
	if !ok {
		t.Fatal("expected a match")
	}
	if asset.Name != "metamod-linux-1.4.zip" {
		t.Fatalf("unexpected asset: %s", asset.Name)
	}
}

func TestRelease_SelectAsset_NoMatch(t *testing.T) {
	release := Release{
		Assets: []Asset{{Name: "metamod-linux-1.4.zip"}},
	}
	if _, ok := release.SelectAsset("*win32*.zip"); ok {
		t.Fatal("expected no match")
	}
}

func TestRelease_SelectAsset_EmptyPatternFallsBackToPrimary(t *testing.T) {
	release := Release{
		Assets: []Asset{
			{Name: "rehlds-dbg-3.15.0.896.7z", Size: 200},
			{Name: "rehlds-bin-3.15.0.896.zip", Size: 100},
		},
	}
	asset, ok := release.SelectAsset("")
	if !ok {
		t.Fatal("expected primary asset fallback")
	}
	if asset.Name != "rehlds-bin-3.15.0.896.zip" {
		t.Fatalf("unexpected asset: %s", asset.Name)
	}
}
