package cmd

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MstchCmBck/quai/config"
	"github.com/MstchCmBck/quai/departures"
	"github.com/spf13/cobra"
)

func TestInitRunEUsesConfiguredProvider(t *testing.T) {
	home := setupInitRunETest(t)
	name, p := registerInitWarmupTestProvider()
	writeInitConfigForTest(t, home, fmt.Sprintf("provider = %q\n", name))

	stdout, stderr, err := executeInitRunEForTest(t, "--api-key", "test-api-key")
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
	if stderr != "" {
		t.Errorf("RunE() stderr = %q, want empty", stderr)
	}
}

func TestInitRunEProviderFlagOverridesConfig(t *testing.T) {
	home := setupInitRunETest(t)
	configuredName, configured := registerInitWarmupTestProvider()
	flagName, flagged := registerInitWarmupTestProvider()
	writeInitConfigForTest(t, home, fmt.Sprintf("provider = %q\n", configuredName))

	_, _, err := executeInitRunEForTest(t, "--api-key", "test-api-key", "--provider", flagName)
	if err != nil {
		t.Fatalf("RunE() error = %v", err)
	}
	if flagged.warmupCalls != 1 {
		t.Errorf("flag provider Warmup() calls = %d, want 1", flagged.warmupCalls)
	}
	if configured.warmupCalls != 0 {
		t.Errorf("configured provider Warmup() calls = %d, want 0", configured.warmupCalls)
	}
}

func TestInitRunERejectsProviderWithoutWarmup(t *testing.T) {
	home := setupInitRunETest(t)
	name := newCommandTestProviderName("testinit-no-warmup")
	p := &initTestProvider{name: name}
	departures.Register(name, func(departures.Settings) (departures.Provider, error) {
		return p, nil
	})
	writeInitConfigForTest(t, home, fmt.Sprintf("provider = %q\n", name))

	_, _, err := executeInitRunEForTest(t, "--api-key", "test-api-key")
	if err == nil {
		t.Fatal("RunE() error = nil, want warmup support error")
	}
	want := fmt.Sprintf("provider %q does not support warmup", name)
	if err.Error() != want {
		t.Errorf("RunE() error = %q, want %q", err, want)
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
}

func (p *initWarmupTestProvider) Warmup(context.Context) error {
	p.warmupCalls++
	return nil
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
	oldAPIKey, oldProviderName := apiKey, providerName
	t.Cleanup(func() {
		apiKey, providerName = oldAPIKey, oldProviderName
	})
	apiKey, providerName = "", ""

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
		RunE:          initCmd.RunE,
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	command.Flags().StringVar(&apiKey, "api-key", apiKey, "")
	addProviderFlag(command)
	command.SetArgs(args)
	command.SetContext(context.Background())
	command.SetOut(&stdout)
	command.SetErr(&stderr)
	err := command.Execute()
	return stdout.String(), stderr.String(), err
}

func writeInitConfigForTest(t *testing.T, home, contents string) {
	t.Helper()
	path := filepath.Join(home, ".config", "quai", "config.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("create config directory: %v", err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
}
