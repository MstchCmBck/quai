package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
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

func TestInitCmd_Success(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	testKey := "idfm-secret-key-12345"
	apiKey = testKey
	_ = initCmd.Flags().Set("api-key", testKey)

	initCmd.SetArgs([]string{"--api-key", testKey})
	err := initCmd.RunE(initCmd, []string{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	configPath := filepath.Join(tmpDir, ".config", "quai", "config.json")
	fileData, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("failed to read created config file: %v", err)
	}

	var config map[string]string
	if err := json.Unmarshal(fileData, &config); err != nil {
		t.Fatalf("failed to unmarshal config json: %v", err)
	}

	if config["api_key"] != testKey {
		t.Fatalf("expected api_key %q, got %q", testKey, config["api_key"])
	}
}
