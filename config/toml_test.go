package config

import (
	"reflect"
	"strings"
	"testing"
)

func TestTOMLMarshalerRoundTrip(t *testing.T) {
	want := &Config{
		Provider: "idfm",
		Providers: map[string]ProviderConfig{
			"idfm":  {APIKey: "test-api-key"},
			"smmag": {APIKey: "other-api-key"},
		},
		Trips: []Trip{
			{Alias: "morning work", StartStation: "Gare de Lyon", Direction: "Melun"},
			{Alias: "Sunday visit", StartStation: "Châtelet - Les Halles", Direction: "Aéroport CDG 2"},
		},
	}
	marshaler := TOMLMarshaler{}

	contents, err := marshaler.Marshal(want)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	got, err := marshaler.Unmarshal(contents)
	if err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Unmarshal() = %#v, want %#v", got, want)
	}
}

func TestTOMLMarshalerNestedLayout(t *testing.T) {
	contents, err := (TOMLMarshaler{}).Marshal(&Config{
		Provider: "idfm",
		Providers: map[string]ProviderConfig{
			"idfm": {APIKey: "test-api-key"},
		},
	})
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	text := string(contents)
	for _, want := range []string{"provider =", "idfm", "[providers.idfm]", "api_key =", "test-api-key"} {
		if !strings.Contains(text, want) {
			t.Errorf("Marshal() contents = %q, want it to contain %q", text, want)
		}
	}
	topLevel, _, _ := strings.Cut(text, "[")
	if strings.Contains(topLevel, "api_key") {
		t.Errorf("Marshal() wrote legacy top-level api_key: %q", text)
	}
}

func TestTOMLMarshalerMigratesLegacyAPIKeyWithProvider(t *testing.T) {
	got, err := (TOMLMarshaler{}).Unmarshal([]byte("provider = \"smmag\"\napi_key = \"legacy-key\"\n"))
	if err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	if got.Provider != "smmag" {
		t.Errorf("Provider = %q, want %q", got.Provider, "smmag")
	}
	if key := got.APIKey("smmag"); key != "legacy-key" {
		t.Errorf("APIKey(smmag) = %q, want %q", key, "legacy-key")
	}
}

func TestTOMLMarshalerMigratesLegacyAPIKeyWithoutProvider(t *testing.T) {
	got, err := (TOMLMarshaler{}).Unmarshal([]byte("api_key = \"legacy-key\"\n"))
	if err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	if got.Provider != "" {
		t.Errorf("Provider = %q, want empty", got.Provider)
	}
	if key := got.APIKey("idfm"); key != "legacy-key" {
		t.Errorf("APIKey(idfm) = %q, want %q", key, "legacy-key")
	}
}

func TestTOMLMarshalerLegacyAPIKeyDoesNotOverrideNestedKey(t *testing.T) {
	contents := `api_key = "legacy-key"
provider = "idfm"

[providers.idfm]
api_key = "nested-key"
`
	got, err := (TOMLMarshaler{}).Unmarshal([]byte(contents))
	if err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	if key := got.APIKey("idfm"); key != "nested-key" {
		t.Errorf("APIKey(idfm) = %q, want %q", key, "nested-key")
	}
}

func TestTOMLMarshalerLegacyAPIKeyDoesNotOverrideEmptyNestedKey(t *testing.T) {
	contents := `api_key = "legacy-key"
provider = "idfm"

[providers.idfm]
api_key = ""
`
	got, err := (TOMLMarshaler{}).Unmarshal([]byte(contents))
	if err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	provider, ok := got.Providers["idfm"]
	if !ok {
		t.Fatal("Providers[idfm] is absent, want an explicitly empty nested key")
	}
	if provider.APIKey != "" {
		t.Errorf("APIKey(idfm) = %q, want empty", provider.APIKey)
	}
}

func TestTOMLMarshalerLegacyAPIKeySaveRoundTrip(t *testing.T) {
	legacy := `api_key = "legacy-key"
provider = "idfm"

[providers.smmag]
api_key = "other-key"

[[trips]]
alias = "morning work"
start_station = "Gare de Lyon"
direction = "Melun"
`
	want := &Config{
		Provider: "idfm",
		Providers: map[string]ProviderConfig{
			"idfm":  {APIKey: "legacy-key"},
			"smmag": {APIKey: "other-key"},
		},
		Trips: []Trip{
			{Alias: "morning work", StartStation: "Gare de Lyon", Direction: "Melun"},
		},
	}
	marshaler := TOMLMarshaler{}
	got, err := marshaler.Unmarshal([]byte(legacy))
	if err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Unmarshal() = %#v, want %#v", got, want)
	}

	saved, err := marshaler.Marshal(got)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	text := string(saved)
	topLevel, _, _ := strings.Cut(text, "[")
	if strings.Contains(topLevel, "api_key") {
		t.Errorf("Marshal() wrote legacy top-level api_key: %q", text)
	}
	if !strings.Contains(text, "[providers.idfm]") {
		t.Errorf("Marshal() contents = %q, want [providers.idfm]", text)
	}
	roundTrip, err := marshaler.Unmarshal(saved)
	if err != nil {
		t.Fatalf("Unmarshal(Marshal()) error = %v", err)
	}
	if !reflect.DeepEqual(roundTrip, want) {
		t.Errorf("Unmarshal(Marshal()) = %#v, want %#v", roundTrip, want)
	}
}

func TestTOMLMarshalerAbsentProvider(t *testing.T) {
	got, err := (TOMLMarshaler{}).Unmarshal([]byte("[providers.idfm]\napi_key = \"test-api-key\"\n"))
	if err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	if got.Provider != "" {
		t.Errorf("Provider = %q, want empty", got.Provider)
	}
	if key := got.APIKey("idfm"); key != "test-api-key" {
		t.Errorf("APIKey(idfm) = %q, want %q", key, "test-api-key")
	}
}

func TestTOMLMarshalerOmitsEmptyProvider(t *testing.T) {
	contents, err := (TOMLMarshaler{}).Marshal(&Config{
		Providers: map[string]ProviderConfig{
			"idfm": {APIKey: "test-api-key"},
		},
	})
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	topLevel, _, _ := strings.Cut(string(contents), "[")
	if strings.Contains(topLevel, "provider =") {
		t.Errorf("Marshal() contents = %q, want no top-level provider key", contents)
	}
}

func TestTOMLMarshalerRejectsInvalidInput(t *testing.T) {
	marshaler := TOMLMarshaler{}
	if _, err := marshaler.Marshal(nil); err == nil {
		t.Fatal("Marshal(nil) error = nil, want an error")
	}
	if _, err := marshaler.Unmarshal([]byte("api_key = [")); err == nil {
		t.Fatal("Unmarshal() error = nil, want a TOML parsing error")
	}
}
