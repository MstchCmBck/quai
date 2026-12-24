package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/MstchCmBck/quai/config"
)

func TestInitCmd_MissingApiKey(t *testing.T) {
	// Reset package-level variable and flag
	apiKey = ""
	_ = initCmd.Flags().Set("api-key", "")

	initCmd.SetArgs([]string{})
	err := initCmd.RunE(initCmd, []string{})
	if err == nil {
		t.Fatalf("expected error when API key is missing, got nil")
	}

	expectedErr := "API key is required. Use --api-key flag"
	if err.Error() != expectedErr {
		t.Fatalf("expected error %q, got %q", expectedErr, err.Error())
	}
}

func TestInitCmd_CreatesConfig(t *testing.T) {
	stubStationReferential(t)
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	testKey := "idfm-secret-key-12345"
	apiKey = testKey
	_ = initCmd.Flags().Set("api-key", testKey)

	if err := initCmd.RunE(initCmd, []string{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	cfg, err := config.NewFileStore(config.TOMLMarshaler{}).Load()
	if err != nil {
		t.Fatalf("failed to load created config: %v", err)
	}
	if cfg.APIKey != testKey {
		t.Fatalf("expected api_key %q, got %q", testKey, cfg.APIKey)
	}
}

func TestInitCmd_UpdatesAPIKeyAndPreservesTrips(t *testing.T) {
	stubStationReferential(t)
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	store := config.NewFileStore(config.TOMLMarshaler{})
	existingTrip := config.Trip{
		Alias:        "morning work",
		StartStation: "Gare de Lyon",
		Direction:    "Melun",
	}
	if err := store.Save(&config.Config{
		APIKey: "old-api-key",
		Trips:  []config.Trip{existingTrip},
	}); err != nil {
		t.Fatalf("failed to seed config: %v", err)
	}

	testKey := "idfm-secret-key-12345"
	apiKey = testKey
	_ = initCmd.Flags().Set("api-key", testKey)

	initCmd.SetArgs([]string{"--api-key", testKey})
	if err := initCmd.RunE(initCmd, []string{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	configPath := filepath.Join(tmpDir, ".config", "quai", "config.toml")
	if _, err := os.Stat(configPath); err != nil {
		t.Fatalf("failed to find created TOML config file: %v", err)
	}

	cfg, err := store.Load()
	if err != nil {
		t.Fatalf("failed to load created config: %v", err)
	}
	if cfg.APIKey != testKey {
		t.Fatalf("expected api_key %q, got %q", testKey, cfg.APIKey)
	}
	if len(cfg.Trips) != 1 || cfg.Trips[0] != existingTrip {
		t.Fatalf("expected existing trips to be preserved, got %#v", cfg.Trips)
	}
}
