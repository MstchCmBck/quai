package config

import (
	"reflect"
	"testing"
)

func TestTOMLMarshalerRoundTrip(t *testing.T) {
	want := &Config{
		APIKey: "test-api-key",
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

func TestTOMLMarshalerRejectsInvalidInput(t *testing.T) {
	marshaler := TOMLMarshaler{}
	if _, err := marshaler.Marshal(nil); err == nil {
		t.Fatal("Marshal(nil) error = nil, want an error")
	}
	if _, err := marshaler.Unmarshal([]byte("api_key = [")); err == nil {
		t.Fatal("Unmarshal() error = nil, want a TOML parsing error")
	}
}
