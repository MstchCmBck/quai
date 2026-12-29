# Adding a provider

Providers implement the ports in `departures` and register a constructor with its registry. The CLI selects a provider by the non-empty `--provider` flag, then the top-level `provider` config key, then the default `idfm`.

## Implement the provider

Create a package at `provider/<name>` with a constructor of this form:

```go
func New(settings departures.Settings) (departures.Provider, error)
```

The returned value must implement `departures.Provider`:

```go
FindStation(ctx context.Context, name string) (departures.Station, error)
Departures(ctx context.Context, station departures.Station) ([]departures.Departure, error)
Name() string
```

It may also implement `departures.Warmup`:

```go
Warmup(ctx context.Context) error
```

`quai departures` only requires `departures.Provider`. `quai init` type-asserts `departures.Warmup` and returns an error when the selected provider does not implement it.

Return `departures.ErrStationNotFound` when no station matches and `departures.ErrMissingAPIKey` when required credentials are absent. These sentinel errors may be wrapped with additional context.

## Cache data

`departures.Open` supplies `Settings.CacheDir` as `os.UserCacheDir()/quai/<name>/` when the caller leaves it empty. On Linux this is `$XDG_CACHE_HOME/quai/<name>/` (or `~/.cache/quai/<name>/`). Use that directory directly; do not add another provider namespace.

Use the generic JSON cache for provider datasets:

```go
c := cache.New[myRecord](settings.CacheDir)
```

The provider remains responsible for its filenames, schema, refresh policy, and network client.

## Register and link the provider

Register the constructor from the provider package's `init()` function:

```go
func init() {
	departures.Register("<name>", New)
}
```

Names must be non-empty and unique; registration panics for an empty name, nil factory, or duplicate name. Then add a blank import to `cmd/providers.go` so binaries that import `cmd` register the provider:

```go
import _ "github.com/MstchCmBck/quai/provider/<name>"
```

Users can select the new provider with `--provider <name>` or:

```toml
provider = "<name>"
```

## Current configuration limits

`api_key` is currently a top-level setting shared by all providers. Provider-specific configuration in a `[providers.<name>]` table is deferred; do not assume that table is already loaded or persisted.

The dependency direction is strict: provider packages import `departures`, and `cmd` blank-imports providers to register them. The `departures` package must never import a provider implementation.
