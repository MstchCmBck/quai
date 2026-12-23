package cmd

import (
	"testing"
)

func TestDeparturesCmd_MissingStation(t *testing.T) {
	// Reset package-level variables and flags
	station = ""
	direction = ""
	_ = departuresCmd.Flags().Set("station", "")
	_ = departuresCmd.Flags().Set("direction", "")

	departuresCmd.SetArgs([]string{})
	err := departuresCmd.RunE(departuresCmd, []string{})
	if err == nil {
		t.Fatalf("expected error when station is missing, got nil")
	}

	expectedErr := "station is required. Use --station flag"
	if err.Error() != expectedErr {
		t.Fatalf("expected error %q, got %q", expectedErr, err.Error())
	}
}

func TestDeparturesCmd_WithStation(t *testing.T) {
	// Reset package-level variables and flags
	station = ""
	direction = ""
	_ = departuresCmd.Flags().Set("station", "Châtelet")
	_ = departuresCmd.Flags().Set("direction", "")
	station = "Châtelet" // ensure package variable matches if bound or manually set

	departuresCmd.SetArgs([]string{"--station", "Châtelet"})
	err := departuresCmd.RunE(departuresCmd, []string{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDeparturesCmd_WithStationAndDirection(t *testing.T) {
	// Reset package-level variables and flags
	station = "Gare de Lyon"
	direction = "La Défense"
	_ = departuresCmd.Flags().Set("station", "Gare de Lyon")
	_ = departuresCmd.Flags().Set("direction", "La Défense")

	departuresCmd.SetArgs([]string{"--station", "Gare de Lyon", "--direction", "La Défense"})
	err := departuresCmd.RunE(departuresCmd, []string{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
