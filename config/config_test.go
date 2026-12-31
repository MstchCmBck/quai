package config

import (
	"errors"
	"reflect"
	"testing"
)

func TestGetAndSetApi(t *testing.T) {
	store := &memoryStore{cfg: &Config{}}
	quaiConfig := NewWithStore(store)

	apiKey, err := quaiConfig.GetApi("idfm")
	if err != nil {
		t.Fatalf("GetApi() error = %v", err)
	}
	if apiKey != "" {
		t.Fatalf("GetApi() = %q, want an empty API key", apiKey)
	}

	if err := quaiConfig.SetApi("idfm", "test-api-key"); err != nil {
		t.Fatalf("SetApi() error = %v", err)
	}
	if store.saveCalls != 1 {
		t.Fatalf("Save() calls = %d, want 1", store.saveCalls)
	}

	apiKey, err = quaiConfig.GetApi("idfm")
	if err != nil {
		t.Fatalf("GetApi() error = %v", err)
	}
	if apiKey != "test-api-key" {
		t.Fatalf("GetApi() = %q, want %q", apiKey, "test-api-key")
	}
	apiKey, err = quaiConfig.GetApi("smmag")
	if err != nil {
		t.Fatalf("GetApi() error = %v", err)
	}
	if apiKey != "" {
		t.Fatalf("GetApi() for another provider = %q, want empty", apiKey)
	}
}

func TestGetProvider(t *testing.T) {
	quaiConfig := NewWithStore(&memoryStore{cfg: &Config{Provider: "idfm"}})

	provider, err := quaiConfig.GetProvider()
	if err != nil {
		t.Fatalf("GetProvider() error = %v", err)
	}
	if provider != "idfm" {
		t.Errorf("GetProvider() = %q, want %q", provider, "idfm")
	}
}

func TestSetApiMakesProviderActive(t *testing.T) {
	store := &memoryStore{cfg: &Config{
		Provider: "idfm",
		Providers: map[string]ProviderConfig{
			"idfm": {APIKey: "old-key"},
		},
	}}
	quaiConfig := NewWithStore(store)

	if err := quaiConfig.SetApi("smmag", "new-key"); err != nil {
		t.Fatalf("SetApi() error = %v", err)
	}
	if store.cfg.Provider != "smmag" {
		t.Errorf("persisted Provider = %q, want %q", store.cfg.Provider, "smmag")
	}
	if got := store.cfg.APIKey("smmag"); got != "new-key" {
		t.Errorf("persisted API key = %q, want %q", got, "new-key")
	}
}

func TestSetApiTrimsProvider(t *testing.T) {
	store := &memoryStore{cfg: &Config{}}
	quaiConfig := NewWithStore(store)

	if err := quaiConfig.SetApi("  idfm\t", "new-key"); err != nil {
		t.Fatalf("SetApi() error = %v", err)
	}
	if store.cfg.Provider != "idfm" {
		t.Errorf("persisted Provider = %q, want %q", store.cfg.Provider, "idfm")
	}
	if got := store.cfg.APIKey("idfm"); got != "new-key" {
		t.Errorf("persisted API key = %q, want %q", got, "new-key")
	}
}

func TestSetApiPreservesOtherProvidersAndTrips(t *testing.T) {
	trip := Trip{Alias: "morning work", StartStation: "Gare de Lyon", Direction: "Melun"}
	store := &memoryStore{cfg: &Config{
		Provider: "idfm",
		Providers: map[string]ProviderConfig{
			"idfm":  {APIKey: "old-key"},
			"smmag": {APIKey: "other-key"},
		},
		Trips: []Trip{trip},
	}}
	quaiConfig := NewWithStore(store)

	if err := quaiConfig.SetApi("idfm", "new-key"); err != nil {
		t.Fatalf("SetApi() error = %v", err)
	}
	if got := store.cfg.APIKey("idfm"); got != "new-key" {
		t.Errorf("persisted idfm API key = %q, want %q", got, "new-key")
	}
	if got := store.cfg.APIKey("smmag"); got != "other-key" {
		t.Errorf("persisted smmag API key = %q, want %q", got, "other-key")
	}
	if !reflect.DeepEqual(store.cfg.Trips, []Trip{trip}) {
		t.Errorf("persisted trips = %#v, want %#v", store.cfg.Trips, []Trip{trip})
	}
}

func TestSetApiRejectsBlankProviderWithoutSaving(t *testing.T) {
	for _, provider := range []string{"", " \t "} {
		t.Run(provider, func(t *testing.T) {
			original := &Config{
				Provider: "idfm",
				Providers: map[string]ProviderConfig{
					"idfm": {APIKey: "old-key"},
				},
			}
			store := &memoryStore{cfg: original}
			quaiConfig := NewWithStore(store)

			if err := quaiConfig.SetApi(provider, "new-key"); !errors.Is(err, ErrProviderRequired) {
				t.Fatalf("SetApi() error = %v, want ErrProviderRequired", err)
			}
			if store.saveCalls != 0 {
				t.Fatalf("Save() calls = %d, want 0", store.saveCalls)
			}
			if store.cfg.Provider != "idfm" || store.cfg.APIKey("idfm") != "old-key" || len(store.cfg.Providers) != 1 {
				t.Fatalf("config changed to %#v, want the original provider and key", store.cfg)
			}
		})
	}
}

func TestGetTrip(t *testing.T) {
	want := Trip{Alias: "morning work", StartStation: "Gare de Lyon", Direction: "Melun"}
	store := &memoryStore{cfg: &Config{Trips: []Trip{want}}}
	quaiConfig := NewWithStore(store)

	got, err := quaiConfig.GetTrip(want.Alias)
	if err != nil {
		t.Fatalf("GetTrip() error = %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("GetTrip() = %#v, want %#v", got, want)
	}

	if _, err := quaiConfig.GetTrip("missing"); !errors.Is(err, ErrTripNotFound) {
		t.Fatalf("GetTrip() error = %v, want ErrTripNotFound", err)
	}
}

func TestCreateTripPersistsImmediately(t *testing.T) {
	store := &memoryStore{cfg: &Config{}}
	quaiConfig := NewWithStore(store)
	want := Trip{Alias: "Sunday visit", StartStation: "Châtelet - Les Halles", Direction: "Aéroport CDG 2"}

	if err := quaiConfig.CreateTrip(want); err != nil {
		t.Fatalf("CreateTrip() error = %v", err)
	}
	if store.saveCalls != 1 {
		t.Fatalf("Save() calls = %d, want 1", store.saveCalls)
	}
	if !reflect.DeepEqual(store.cfg.Trips, []Trip{want}) {
		t.Fatalf("persisted trips = %#v, want %#v", store.cfg.Trips, []Trip{want})
	}

	got, err := quaiConfig.GetTrip(want.Alias)
	if err != nil {
		t.Fatalf("GetTrip() error = %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("GetTrip() = %#v, want %#v", got, want)
	}
}

func TestCreateTripRejectsDuplicateAlias(t *testing.T) {
	trip := Trip{Alias: "morning work"}
	store := &memoryStore{cfg: &Config{Trips: []Trip{trip}}}
	quaiConfig := NewWithStore(store)

	if err := quaiConfig.CreateTrip(trip); !errors.Is(err, ErrDuplicateTrip) {
		t.Fatalf("CreateTrip() error = %v, want ErrDuplicateTrip", err)
	}
	if store.saveCalls != 0 {
		t.Fatalf("Save() calls = %d, want 0", store.saveCalls)
	}
}

func TestCreateTripRequiresAlias(t *testing.T) {
	quaiConfig := NewWithStore(&memoryStore{cfg: &Config{}})

	if err := quaiConfig.CreateTrip(Trip{}); !errors.Is(err, ErrTripAliasRequired) {
		t.Fatalf("CreateTrip() error = %v, want ErrTripAliasRequired", err)
	}
}

type memoryStore struct {
	cfg       *Config
	saveCalls int
}

func (s *memoryStore) Load() (*Config, error) {
	if s.cfg == nil {
		return &Config{}, nil
	}

	cfg := *s.cfg
	cfg.Trips = append([]Trip(nil), s.cfg.Trips...)
	if s.cfg.Providers != nil {
		cfg.Providers = make(map[string]ProviderConfig, len(s.cfg.Providers))
		for name, provider := range s.cfg.Providers {
			cfg.Providers[name] = provider
		}
	}
	return &cfg, nil
}

func (s *memoryStore) Save(cfg *Config) error {
	s.cfg = cfg
	s.saveCalls++
	return nil
}
