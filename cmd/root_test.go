package cmd

import (
	"testing"
)

func TestRootCmd_Properties(t *testing.T) {
	if rootCmd.Use != "quai" {
		t.Fatalf("expected Use to be 'quai', got %q", rootCmd.Use)
	}
	if rootCmd.Short == "" {
		t.Fatalf("expected Short description to be non-empty")
	}
	if rootCmd.Long == "" {
		t.Fatalf("expected Long description to be non-empty")
	}
}

func TestRootCmd_ExecuteHelp(t *testing.T) {
	rootCmd.SetArgs([]string{"--help"})
	err := rootCmd.Execute()
	if err != nil {
		t.Fatalf("unexpected error executing root help: %v", err)
	}
}
