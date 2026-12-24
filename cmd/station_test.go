package cmd

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	stationref "github.com/MstchCmBck/quai/station"
	"github.com/spf13/cobra"
)

func stubStationReferential(t *testing.T) {
	t.Helper()
	original := fetchStationReferential
	fetchStationReferential = func(context.Context, *http.Client) error { return nil }
	t.Cleanup(func() { fetchStationReferential = original })
}

func TestInitCmd_FetchesStationReferential(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	original := fetchStationReferential
	called := false
	fetchStationReferential = func(context.Context, *http.Client) error {
		called = true
		return nil
	}
	t.Cleanup(func() { fetchStationReferential = original })

	apiKey = "test-api-key"
	if err := initCmd.RunE(initCmd, nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !called {
		t.Fatal("expected init to fetch the station referential")
	}
}

func TestInitCmd_ReportsStationFetchFailure(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	original := fetchStationReferential
	fetchStationReferential = func(context.Context, *http.Client) error {
		return errors.New("network unavailable")
	}
	t.Cleanup(func() { fetchStationReferential = original })

	apiKey = "test-api-key"
	err := initCmd.RunE(initCmd, nil)
	if err == nil || !strings.Contains(err.Error(), "failed to cache station referential") {
		t.Fatalf("expected station fetch error, got %v", err)
	}
}

func TestDeparturesCmd_RegistersStationCompletions(t *testing.T) {
	for _, flag := range []string{"station", "direction"} {
		if _, ok := departuresCmd.GetFlagCompletionFunc(flag); !ok {
			t.Errorf("expected %s flag completion to be registered", flag)
		}
	}
}

func TestCompleteStationNames(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cache, err := stationref.NewCache()
	if err != nil {
		t.Fatalf("create cache: %v", err)
	}
	want := []string{"Châtelet", "Châtelet - Les Halles", "Gare de Lyon"}
	if err := cache.Save([]stationref.Station{
		{Name: "Gare de Lyon"},
		{Name: "Châtelet"},
		{Name: "Châtelet"},
		{Name: "Châtelet - Les Halles"},
		{Name: "Austerlitz"},
	}); err != nil {
		t.Fatalf("save cache: %v", err)
	}

	got, directive := completeStationNames(nil, nil, "châ")
	if !reflect.DeepEqual(got, want[:2]) {
		t.Fatalf("completions = %#v, want %#v", got, want[:2])
	}
	if directive != cobra.ShellCompDirectiveNoFileComp {
		t.Fatalf("directive = %v, want NoFileComp", directive)
	}
}

func TestCompleteStationNames_MissingCache(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	got, directive := completeStationNames(nil, nil, "")
	if len(got) != 0 {
		t.Fatalf("completions = %#v, want none", got)
	}
	if directive != cobra.ShellCompDirectiveNoFileComp {
		t.Fatalf("directive = %v, want NoFileComp", directive)
	}
}
