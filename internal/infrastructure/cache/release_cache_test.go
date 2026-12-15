package cache

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

// fakeRepo is a configurable ReleaseRepository for cache tests.
type fakeRepo struct {
	mu        sync.Mutex
	calls     int
	release   entity.Release
	err       error
	sleep     time.Duration
	callDelay time.Duration
}

func (f *fakeRepo) GetLatestRelease(_ context.Context, _ entity.Component, _ entity.ComponentSource) (entity.Release, error) {
	f.mu.Lock()
	f.calls++
	delay := f.callDelay
	f.mu.Unlock()
	if delay > 0 {
		time.Sleep(delay)
	}
	if f.err != nil {
		return entity.Release{}, f.err
	}
	return f.release, nil
}

func (f *fakeRepo) GetReleaseByTag(_ context.Context, _ entity.Component, _ entity.ComponentSource, _ string) (entity.Release, error) {
	f.mu.Lock()
	f.calls++
	f.mu.Unlock()
	if f.err != nil {
		return entity.Release{}, f.err
	}
	return f.release, nil
}

func (f *fakeRepo) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

var (
	testComponent = entity.Component{ID: "rehlds", Name: "ReHLDS", Sources: []entity.ComponentSource{{URL: "https://github.com/rehlds/ReHLDS"}}}
	testRelease   = entity.Release{
		TagName: "3.13.0.782",
		Assets: []entity.Asset{
			{Name: "rehlds-bin-3.13.0.782.zip", Size: 100, BrowserDownloadURL: "https://github.com/rehlds/ReHLDS/releases/download/3.13.0.782/rehlds-bin-3.13.0.782.zip"},
		},
	}
	testErr = errors.New("api unavailable")
)

func newFakeRelease() entity.Release {
	r := testRelease
	r.Assets = make([]entity.Asset, len(testRelease.Assets))
	copy(r.Assets, testRelease.Assets)
	return r
}

func TestGetLatestReleaseMissThenHit(t *testing.T) {
	inner := &fakeRepo{release: newFakeRelease()}
	dir := t.TempDir()
	c := NewReleaseCacheAt(inner, filepath.Join(dir, "cache.json"), time.Hour, false)

	first, err := c.GetLatestRelease(context.Background(), testComponent, testComponent.Sources[0])
	if err != nil {
		t.Fatalf("first GetLatestRelease: %v", err)
	}
	if first.TagName != testRelease.TagName {
		t.Errorf("first TagName = %q, want %q", first.TagName, testRelease.TagName)
	}
	if inner.callCount() != 1 {
		t.Errorf("inner calls after miss = %d, want 1", inner.callCount())
	}

	second, err := c.GetLatestRelease(context.Background(), testComponent, testComponent.Sources[0])
	if err != nil {
		t.Fatalf("second GetLatestRelease: %v", err)
	}
	if second.TagName != testRelease.TagName {
		t.Errorf("second TagName = %q, want %q", second.TagName, testRelease.TagName)
	}
	if inner.callCount() != 1 {
		t.Errorf("inner calls after hit = %d, want 1 (cache hit)", inner.callCount())
	}
}

func TestGetLatestReleasePersistsAcrossInstances(t *testing.T) {
	inner := &fakeRepo{release: newFakeRelease()}
	path := filepath.Join(t.TempDir(), "cache.json")
	c1 := NewReleaseCacheAt(inner, path, time.Hour, false)
	if _, err := c1.GetLatestRelease(context.Background(), testComponent, testComponent.Sources[0]); err != nil {
		t.Fatalf("c1 GetLatestRelease: %v", err)
	}

	inner2 := &fakeRepo{release: newFakeRelease()}
	c2 := NewReleaseCacheAt(inner2, path, time.Hour, false)
	got, err := c2.GetLatestRelease(context.Background(), testComponent, testComponent.Sources[0])
	if err != nil {
		t.Fatalf("c2 GetLatestRelease: %v", err)
	}
	if got.TagName != testRelease.TagName {
		t.Errorf("TagName = %q, want %q", got.TagName, testRelease.TagName)
	}
	// A fresh cache entry must not hit the network again.
	if inner2.callCount() != 0 {
		t.Errorf("inner calls after cache load = %d, want 0", inner2.callCount())
	}
}

func TestGetLatestReleaseExpiryRefetches(t *testing.T) {
	inner := &fakeRepo{release: newFakeRelease()}
	c := NewReleaseCacheAt(inner, filepath.Join(t.TempDir(), "cache.json"), time.Millisecond, false)

	if _, err := c.GetLatestRelease(context.Background(), testComponent, testComponent.Sources[0]); err != nil {
		t.Fatalf("first GetLatestRelease: %v", err)
	}
	time.Sleep(2 * time.Millisecond)
	if _, err := c.GetLatestRelease(context.Background(), testComponent, testComponent.Sources[0]); err != nil {
		t.Fatalf("second GetLatestRelease: %v", err)
	}
	if inner.callCount() != 2 {
		t.Errorf("inner calls after expiry = %d, want 2", inner.callCount())
	}
}

func TestGetLatestReleaseStaleOnError(t *testing.T) {
	inner := &fakeRepo{release: newFakeRelease()}
	path := filepath.Join(t.TempDir(), "cache.json")
	c := NewReleaseCacheAt(inner, path, 0, false)

	if _, err := c.GetLatestRelease(context.Background(), testComponent, testComponent.Sources[0]); err != nil {
		t.Fatalf("seed GetLatestRelease: %v", err)
	}

	// Expire the entry, then fail the API: the stale value must be returned.
	time.Sleep(time.Millisecond)
	inner.err = testErr
	c2 := NewReleaseCacheAt(inner, path, 0, false)
	got, err := c2.GetLatestRelease(context.Background(), testComponent, testComponent.Sources[0])
	if err != nil {
		t.Fatalf("stale GetLatestRelease returned error: %v", err)
	}
	if got.TagName != testRelease.TagName {
		t.Errorf("stale TagName = %q, want %q", got.TagName, testRelease.TagName)
	}
}

func TestGetLatestReleaseErrorWithoutCache(t *testing.T) {
	inner := &fakeRepo{err: testErr}
	c := NewReleaseCacheAt(inner, filepath.Join(t.TempDir(), "cache.json"), time.Hour, false)
	if _, err := c.GetLatestRelease(context.Background(), testComponent, testComponent.Sources[0]); !errors.Is(err, testErr) {
		t.Fatalf("GetLatestRelease err = %v, want %v", err, testErr)
	}
}

func TestGetLatestReleaseForceRefresh(t *testing.T) {
	inner := &fakeRepo{release: newFakeRelease()}
	c := NewReleaseCacheAt(inner, filepath.Join(t.TempDir(), "cache.json"), time.Hour, true)

	for i := 0; i < 2; i++ {
		if _, err := c.GetLatestRelease(context.Background(), testComponent, testComponent.Sources[0]); err != nil {
			t.Fatalf("GetLatestRelease #%d: %v", i+1, err)
		}
	}
	if inner.callCount() != 2 {
		t.Errorf("inner calls with forceRefresh = %d, want 2", inner.callCount())
	}
}

func TestGetLatestReleaseIgnoresCorruptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	inner := &fakeRepo{release: newFakeRelease()}
	c := NewReleaseCacheAt(inner, path, time.Hour, false)
	if _, err := c.GetLatestRelease(context.Background(), testComponent, testComponent.Sources[0]); err != nil {
		t.Fatalf("GetLatestRelease with corrupt file: %v", err)
	}
	if inner.callCount() != 1 {
		t.Errorf("inner calls with corrupt file = %d, want 1", inner.callCount())
	}
}

func TestGetLatestReleaseIgnoresVersionMismatch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.json")
	if err := os.WriteFile(path, []byte(`{"version":99,"releases":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	inner := &fakeRepo{release: newFakeRelease()}
	c := NewReleaseCacheAt(inner, path, time.Hour, false)
	if _, err := c.GetLatestRelease(context.Background(), testComponent, testComponent.Sources[0]); err != nil {
		t.Fatalf("GetLatestRelease with version mismatch: %v", err)
	}
	if inner.callCount() != 1 {
		t.Errorf("inner calls with version mismatch = %d, want 1", inner.callCount())
	}
}

func TestGetLatestReleaseConcurrent(t *testing.T) {
	inner := &fakeRepo{release: newFakeRelease(), callDelay: time.Millisecond}
	path := filepath.Join(t.TempDir(), "cache.json")
	c := NewReleaseCacheAt(inner, path, time.Hour, false)

	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := c.GetLatestRelease(context.Background(), testComponent, testComponent.Sources[0])
			if err != nil {
				errs <- err
				return
			}
			if got.TagName != testRelease.TagName {
				errs <- errors.New("unexpected tag in concurrent call")
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

func TestOfficialAMXXDoesNotReturnStaleMetadataWithoutVerifiedArchives(t *testing.T) {
	now := time.Now()
	c := NewReleaseCacheAt(&fakeRepo{err: entity.ErrGitHubRateLimited}, "", time.Hour, false)
	src := entity.ComponentSource{URL: "https://github.com/alliedmodders/amxmodx", Kind: "github", BuildSeries: "1.10.0"}
	comp := entity.Component{ID: "amxmodx", Sources: []entity.ComponentSource{src}}
	c.entries[cacheKey(comp, src)] = cacheEntry{FetchedAt: now.Add(-2 * time.Hour), TagName: "1.10.0.5491"}
	if got, err := c.GetLatestRelease(context.Background(), comp, src); !errors.Is(err, entity.ErrGitHubRateLimited) || got.TagName != "" {
		t.Fatalf("unverified old metadata was used: %v %v", got, err)
	}
}
