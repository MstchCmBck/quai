package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

var apiKey string

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Initialize quai configuration and store API key",
	Long:  `Initialize quai by providing your Île-de-France Mobilités API key. The key is stored locally in ~/.config/quai/config.json.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if apiKey == "" {
			return fmt.Errorf("API key is required. Use --api-key flag")
		}

		home, err := os.UserHomeDir()
		if err != nil {
			return fmt.Errorf("failed to get user home directory: %w", err)
		}

		configDir := filepath.Join(home, ".config", "quai")
		if err := os.MkdirAll(configDir, 0700); err != nil {
			return fmt.Errorf("failed to create config directory: %w", err)
		}

		configPath := filepath.Join(configDir, "config.json")
		configData := map[string]string{
			"api_key": apiKey,
		}

		fileData, err := json.MarshalIndent(configData, "", "  ")
		if err != nil {
			return fmt.Errorf("failed to marshal config: %w", err)
		}

		if err := os.WriteFile(configPath, fileData, 0600); err != nil {
			return fmt.Errorf("failed to write config file: %w", err)
		}

		fmt.Printf("Successfully initialized quai! Configuration saved to %s\n", configPath)
		return nil
	},
}

func init() {
	initCmd.Flags().StringVar(&apiKey, "api-key", "", "Île-de-France Mobilités API key")
	_ = initCmd.MarkFlagRequired("api-key")
	rootCmd.AddCommand(initCmd)
}
