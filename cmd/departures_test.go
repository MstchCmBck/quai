package cmd

import (
	"testing"

	"github.com/MstchCmBck/quai/config"
)

func TestDeparturesCmd_MissingStation(t *testing.T) {
	setDeparturesFlags(t, "", "")

	err := departuresCmd.RunE(departuresCmd, []string{})
	if err == nil {
		t.Fatalf("expected error when station is missing, got nil")
	}

	expectedErr := "station is required. Use --station flag"
	if err.Error() != expectedErr {
		t.Fatalf("expected error %q, got %q", expectedErr, err.Error())
	}
}

func TestDeparturesCmd_RequiresAPIKey(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	setDeparturesFlags(t, "Châtelet", "")

	err := departuresCmd.RunE(departuresCmd, []string{})
	if err == nil {
		t.Fatalf("expected error when API key is missing, got nil")
	}

	expectedErr := "API key is not configured. Run 'quai init --api-key YOUR_API_KEY' first"
	if err.Error() != expectedErr {
		t.Fatalf("expected error %q, got %q", expectedErr, err.Error())
	}
}

func TestDeparturesCmd_WithStation(t *testing.T) {
	seedDeparturesConfig(t, "test-api-key")
	setDeparturesFlags(t, "Châtelet", "")

	if err := departuresCmd.RunE(departuresCmd, []string{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDeparturesCmd_WithStationAndDirection(t *testing.T) {
	seedDeparturesConfig(t, "test-api-key")
	setDeparturesFlags(t, "Gare de Lyon", "La Défense")

	if err := departuresCmd.RunE(departuresCmd, []string{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func setDeparturesFlags(t *testing.T, stationName, directionName string) {
	t.Helper()

	station = stationName
	direction = directionName
	if err := departuresCmd.Flags().Set("station", stationName); err != nil {
		t.Fatalf("failed to set station flag: %v", err)
	}
	if err := departuresCmd.Flags().Set("direction", directionName); err != nil {
		t.Fatalf("failed to set direction flag: %v", err)
	}
}

func seedDeparturesConfig(t *testing.T, apiKey string) {
	t.Helper()

	t.Setenv("HOME", t.TempDir())
	store := config.NewFileStore(config.TOMLMarshaler{})
	if err := store.Save(&config.Config{APIKey: apiKey}); err != nil {
		t.Fatalf("failed to seed config: %v", err)
	}
}
