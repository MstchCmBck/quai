package config

import (
	"reflect"
	"strings"
	"testing"
)

func TestTOMLMarshalerRoundTrip(t *testing.T) {
	want := &Config{
		APIKey:   "test-api-key",
		Provider: "idfm",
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

func TestTOMLMarshalerAbsentProvider(t *testing.T) {
	marshaler := TOMLMarshaler{}
	got, err := marshaler.Unmarshal([]byte("api_key = \"test-api-key\"\n"))
	if err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	if got.Provider != "" {
		t.Errorf("Provider = %q, want empty", got.Provider)
	}
}

func TestTOMLMarshalerOmitsEmptyProvider(t *testing.T) {
	contents, err := (TOMLMarshaler{}).Marshal(&Config{APIKey: "test-api-key"})
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	if strings.Contains(string(contents), "provider") {
		t.Errorf("Marshal() contents = %q, want no provider key", contents)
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
