package cmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MstchCmBck/quai/config"
	"github.com/MstchCmBck/quai/departures"
	"github.com/spf13/cobra"
)

func TestInitRunEInitializesProvider(t *testing.T) {
	home := setupInitRunETest(t)
	name, p := registerInitWarmupTestProvider()

	stdout, stderr, err := executeInitRunEForTest(t, name, "--api-key", "test-api-key")
	if err != nil {
		t.Fatalf("RunE() error = %v", err)
	}
	if p.warmupCalls != 1 {
		t.Errorf("Warmup() calls = %d, want 1", p.warmupCalls)
	}
	configPath := filepath.Join(home, ".config", "quai", "config.toml")
	want := fmt.Sprintf("Successfully initialized quai! Configuration saved to %s\nStation referential cached\nLine referential cached\n", configPath)
	if stdout != want {
		t.Errorf("RunE() stdout = %q, want %q", stdout, want)
	}
	for _, line := range []string{"Station referential cached\n", "Line referential cached\n"} {
		if strings.Count(stdout, line) != 1 {
			t.Errorf("RunE() stdout = %q, want exactly one %q line", stdout, line)
		}
	}
	cfg, err := config.New(config.TOMLMarshaler{}).Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.Provider != name {
		t.Errorf("config provider = %q, want %q", cfg.Provider, name)
	}
	if key := cfg.APIKey(name); key != "test-api-key" {
		t.Errorf("config API key = %q, want %q", key, "test-api-key")
	}
	if stderr != "" {
		t.Errorf("RunE() stderr = %q, want empty", stderr)
	}
}

func TestInitRunERequiresProvider(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "missing", args: []string{"--api-key", "test-api-key"}},
		{name: "empty", args: []string{"", "--api-key", "test-api-key"}},
		{name: "blank", args: []string{"  ", "--api-key", "test-api-key"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := setupInitRunETest(t)

			_, _, err := executeInitRunEForTest(t, tt.args...)
			if !errors.Is(err, config.ErrProviderRequired) {
				t.Fatalf("RunE() error = %v, want ErrProviderRequired", err)
			}
			assertInitConfigNotWritten(t, home)
		})
	}
}

func TestInitRunERejectsExtraArgs(t *testing.T) {
	home := setupInitRunETest(t)

	_, _, err := executeInitRunEForTest(t, "idfm", "extra", "--api-key", "test-api-key")
	if err == nil {
		t.Fatal("RunE() error = nil, want an argument count error")
	}
	want := "accepts 1 arg(s), received 2"
	if err.Error() != want {
		t.Errorf("RunE() error = %q, want %q", err, want)
	}
	assertInitConfigNotWritten(t, home)
}

func TestInitCommandDefinition(t *testing.T) {
	if got, want := initCmd.Use, "init <provider>"; got != want {
		t.Errorf("initCmd.Use = %q, want %q", got, want)
	}
	if initCmd.Flags().Lookup("provider") != nil {
		t.Error("initCmd registers a --provider flag, want it removed")
	}
	if initCmd.Flags().Lookup("api-key") == nil {
		t.Error("initCmd does not register --api-key")
	}
	if err := initCmd.Args(initCmd, nil); !errors.Is(err, config.ErrProviderRequired) {
		t.Errorf("Args(nil) error = %v, want ErrProviderRequired", err)
	}
	if err := initCmd.Args(initCmd, []string{"idfm"}); err != nil {
		t.Errorf("Args([idfm]) error = %v, want nil", err)
	}
	if err := initCmd.Args(initCmd, []string{"idfm", "extra"}); err == nil {
		t.Error("Args([idfm extra]) error = nil, want an argument count error")
	}
}

func TestInitRunERequiresAPIKey(t *testing.T) {
	home := setupInitRunETest(t)
	name, p := registerInitWarmupTestProvider()

	_, _, err := executeInitRunEForTest(t, name)
	if err == nil {
		t.Fatal("RunE() error = nil, want API key error")
	}
	want := "API key is required. Use --api-key flag"
	if err.Error() != want {
		t.Errorf("RunE() error = %q, want %q", err, want)
	}
	if p.warmupCalls != 0 {
		t.Errorf("Warmup() calls = %d, want 0", p.warmupCalls)
	}
	assertInitConfigNotWritten(t, home)
}

func TestInitRunERejectsUnknownProviderWithoutWritingConfig(t *testing.T) {
	home := setupInitRunETest(t)
	name := newCommandTestProviderName("testinit-unknown")

	_, _, err := executeInitRunEForTest(t, name, "--api-key", "test-api-key")
	if !errors.Is(err, departures.ErrUnknownProvider) {
		t.Fatalf("RunE() error = %v, want ErrUnknownProvider", err)
	}
	assertInitConfigNotWritten(t, home)
}

func TestInitRunERejectsProviderWithoutWarmupWithoutWritingConfig(t *testing.T) {
	home := setupInitRunETest(t)
	name := newCommandTestProviderName("testinit-no-warmup")
	p := &initTestProvider{name: name}
	departures.Register(name, func(departures.Settings) (departures.Provider, error) {
		return p, nil
	})

	_, _, err := executeInitRunEForTest(t, name, "--api-key", "test-api-key")
	if err == nil {
		t.Fatal("RunE() error = nil, want warmup support error")
	}
	want := fmt.Sprintf("provider %q does not support warmup", name)
	if err.Error() != want {
		t.Errorf("RunE() error = %q, want %q", err, want)
	}
	assertInitConfigNotWritten(t, home)
}

func TestInitRunEWarmupFailureDoesNotWriteConfig(t *testing.T) {
	home := setupInitRunETest(t)
	name, p := registerInitWarmupTestProvider()
	wantErr := errors.New("warmup failed")
	p.warmupErr = wantErr

	stdout, _, err := executeInitRunEForTest(t, name, "--api-key", "test-api-key")
	if !errors.Is(err, wantErr) {
		t.Fatalf("RunE() error = %v, want %v", err, wantErr)
	}
	if p.warmupCalls != 1 {
		t.Errorf("Warmup() calls = %d, want 1", p.warmupCalls)
	}
	if stdout != "" {
		t.Errorf("RunE() stdout = %q, want empty", stdout)
	}
	assertInitConfigNotWritten(t, home)
}

func TestInitRunEPreservesOtherProviderKeys(t *testing.T) {
	setupInitRunETest(t)
	firstName, first := registerInitWarmupTestProvider()
	secondName, second := registerInitWarmupTestProvider()

	if _, _, err := executeInitRunEForTest(t, firstName, "--api-key", "first-key"); err != nil {
		t.Fatalf("first RunE() error = %v", err)
	}
	if _, _, err := executeInitRunEForTest(t, secondName, "--api-key", "second-key"); err != nil {
		t.Fatalf("second RunE() error = %v", err)
	}

	cfg, err := config.New(config.TOMLMarshaler{}).Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.Provider != secondName {
		t.Errorf("config provider = %q, want %q", cfg.Provider, secondName)
	}
	if key := cfg.APIKey(firstName); key != "first-key" {
		t.Errorf("first provider API key = %q, want %q", key, "first-key")
	}
	if key := cfg.APIKey(secondName); key != "second-key" {
		t.Errorf("second provider API key = %q, want %q", key, "second-key")
	}
	if first.warmupCalls != 1 || second.warmupCalls != 1 {
		t.Errorf("Warmup() calls = (%d, %d), want (1, 1)", first.warmupCalls, second.warmupCalls)
	}
}

type initTestProvider struct {
	name string
}

func (p *initTestProvider) Name() string { return p.name }

func (*initTestProvider) FindStation(context.Context, string) (departures.Station, error) {
	return departures.Station{Name: "Central"}, nil
}

func (*initTestProvider) Departures(context.Context, departures.Station) ([]departures.Departure, error) {
	return nil, nil
}

type initWarmupTestProvider struct {
	initTestProvider
	warmupCalls int
	warmupErr   error
}

func (p *initWarmupTestProvider) Warmup(context.Context) error {
	p.warmupCalls++
	return p.warmupErr
}

func registerInitWarmupTestProvider() (string, *initWarmupTestProvider) {
	name := newCommandTestProviderName("testinit-warm")
	p := &initWarmupTestProvider{initTestProvider: initTestProvider{name: name}}
	departures.Register(name, func(departures.Settings) (departures.Provider, error) {
		return p, nil
	})
	return name, p
}

func setupInitRunETest(t *testing.T) string {
	t.Helper()
	oldAPIKey := apiKey
	t.Cleanup(func() {
		apiKey = oldAPIKey
	})
	apiKey = ""

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	return home
}

func executeInitRunEForTest(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	command := &cobra.Command{
		Use:           initCmd.Use,
		Args:          initCmd.Args,
		RunE:          initCmd.RunE,
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	command.Flags().StringVar(&apiKey, "api-key", "", "")
	command.SetArgs(args)
	command.SetContext(context.Background())
	command.SetOut(&stdout)
	command.SetErr(&stderr)
	err := command.Execute()
	return stdout.String(), stderr.String(), err
}

func assertInitConfigNotWritten(t *testing.T, home string) {
	t.Helper()
	path := filepath.Join(home, ".config", "quai", "config.toml")
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("config stat error = %v, want os.ErrNotExist", err)
	}
}
