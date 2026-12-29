package departures

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
)

var registryTestNameID atomic.Uint64

type registryTestProvider struct {
	name string
}

func (p *registryTestProvider) FindStation(context.Context, string) (Station, error) {
	return Station{}, nil
}

func (p *registryTestProvider) Departures(context.Context, Station) ([]Departure, error) {
	return nil, nil
}

func (p *registryTestProvider) Name() string { return p.name }

func TestRegisterOpenRoundTrip(t *testing.T) {
	name := newRegistryTestName("round-trip")
	want := &registryTestProvider{name: name}
	var gotSettings Settings
	Register(name, func(s Settings) (Provider, error) {
		gotSettings = s
		return want, nil
	})

	got, err := Open(name, Settings{CacheDir: "explicit-cache", APIKey: "test-key"})
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if got != want {
		t.Fatalf("Open() provider = %p, want %p", got, want)
	}
	wantSettings := Settings{CacheDir: "explicit-cache", APIKey: "test-key"}
	if gotSettings != wantSettings {
		t.Errorf("factory settings = %#v, want %#v", gotSettings, wantSettings)
	}
}

func TestOpenUnknownProvider(t *testing.T) {
	name := newRegistryTestName("unknown")
	want := fmt.Sprintf("unknown provider %q (available: %s)", name, strings.Join(Names(), ", "))

	got, err := Open(name, Settings{})
	if !errors.Is(err, ErrUnknownProvider) {
		t.Fatalf("Open() error = %v, want ErrUnknownProvider", err)
	}
	if got != nil {
		t.Errorf("Open() provider = %#v, want nil", got)
	}
	if err.Error() != want {
		t.Errorf("Open() error = %q, want %q", err, want)
	}
}

func TestNamesSortedAndReturnsCopy(t *testing.T) {
	Register(newRegistryTestName("names-z"), newRegistryTestFactory)
	Register(newRegistryTestName("names-a"), newRegistryTestFactory)

	got := Names()
	want := append([]string(nil), got...)
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Names() = %q, want sorted %q", got, want)
	}

	got[0] = "mutated"
	if next := Names(); !reflect.DeepEqual(next, want) {
		t.Errorf("Names() after mutating previous result = %q, want %q", next, want)
	}
}

func TestRegisterPanics(t *testing.T) {
	t.Run("empty name", func(t *testing.T) {
		requireRegistryPanic(t, func() { Register("", newRegistryTestFactory) })
	})
	t.Run("nil factory", func(t *testing.T) {
		requireRegistryPanic(t, func() { Register(newRegistryTestName("nil"), nil) })
	})
	t.Run("duplicate", func(t *testing.T) {
		name := newRegistryTestName("duplicate")
		Register(name, newRegistryTestFactory)
		requireRegistryPanic(t, func() { Register(name, newRegistryTestFactory) })
	})
}

func TestOpenSuppliesProviderCacheDir(t *testing.T) {
	requireXDGCacheDir(t)
	cacheHome := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cacheHome)
	name := newRegistryTestName("cache-dir")
	var gotSettings Settings
	Register(name, func(s Settings) (Provider, error) {
		gotSettings = s
		return &registryTestProvider{name: name}, nil
	})

	if _, err := Open(name, Settings{APIKey: "test-key"}); err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	want := Settings{
		CacheDir: filepath.Join(cacheHome, "quai", name),
		APIKey:   "test-key",
	}
	if gotSettings != want {
		t.Errorf("factory settings = %#v, want %#v", gotSettings, want)
	}
}

func TestOpenUnknownProviderDoesNotResolveCacheDir(t *testing.T) {
	requireXDGCacheDir(t)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", "relative-cache")

	_, err := Open(newRegistryTestName("unknown-broken-cache"), Settings{})
	if !errors.Is(err, ErrUnknownProvider) {
		t.Fatalf("Open() error = %v, want ErrUnknownProvider", err)
	}
}

func newRegistryTestFactory(Settings) (Provider, error) {
	return &registryTestProvider{}, nil
}

func newRegistryTestName(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, registryTestNameID.Add(1))
}

func requireRegistryPanic(t *testing.T, f func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Error("Register() did not panic")
		}
	}()
	f()
}

func requireXDGCacheDir(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("os.UserCacheDir ignores XDG_CACHE_HOME on " + runtime.GOOS)
	}
}
