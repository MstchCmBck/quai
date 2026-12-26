# quai

Next departures in Île-de-France.

`quai` shows the next train, tram, or metro departing from a selected station, using Île-de-France Mobilité data.

## Installation

```bash
go build -o quai
```

## Usage

### 1. Initialize API Key
Configure your Île-de-France Mobilités API key:
```bash
quai init --api-key YOUR_API_KEY
```

Initialization also downloads the official IDFM **Référentiel des arrêts : Arrêts**, **Périmètre des données temps réel disponibles**, and **Référentiel des lignes** datasets. It caches the joined station data at `~/.local/cache/quai/stations.json` and the line names at `~/.local/cache/quai/lines.json`. The cached names are used for `--station` and `--direction` shell completion; no network request is needed for completion.

The source datasets are available at <https://data.iledefrance-mobilites.fr/explore/dataset/arrets/>, <https://data.iledefrance.fr/explore/dataset/perimetre-des-donnees-temps-reel-disponibles-sur-la-plateforme-dechanges-stif/>, and <https://data.iledefrance-mobilites.fr/explore/dataset/referentiel-des-lignes/>.

Station names are resolved from this cache without another network request. Matching ignores case, accents, punctuation, and repeated whitespace. The resolver uses the dataset's `arrid` field to build the PRIM Stop Point identifier `STIF:StopPoint:Q:<arrid>:`; for example, `arrid=473921` becomes `STIF:StopPoint:Q:473921:`.

Use `--line` / `-l` for a line name or LineRef and `--direction` / `-d` for the destination label. Accepted line references include `STIF:Line::C01742:`, `IDFM:C01742`, and `C01742`:

```bash
quai departures -s "Montgeron - Crosne" -l "D" -d "Goussainville"
```

The resolver uses the cached line referential, and short names such as `D` are disambiguated using the lines served by the selected station. If both an ordinary line and a replacement line match a name, the ordinary line is preferred. Multiple ordinary matches produce an ambiguity error listing their LineRefs.

For compatibility, when `--line` is omitted, `--direction` also accepts the legacy combined form `RER D - Goussainville` and direct LineRefs. An explicit `--line` takes precedence; in that case `--direction` is always treated as the literal destination.

The line/stop join uses the real-time perimeter dataset's `line` and `siri_stoppointref` fields, which directly provide PRIM Q StopPoint identifiers. Exactly one cached StopPoint candidate is returned without a live request. When multiple candidates have non-empty ZoneIDs that all normalize to the same StopArea, named station+line resolution prefers that shared StopArea monitoring ref (for example, `STIF:StopArea:SP:47684:` for Montgeron - Crosne) without requiring a destination or querying PRIM. This allows the Montgeron - Crosne example above to resolve even when `Goussainville` is not the train terminus.

When candidates do not share a StopArea and a destination is supplied, quai queries the live PRIM **StopMonitoring** API using the candidates' ZoneIDs (falling back to StopPoint IDs when no ZoneID exists) and selects only a unique line-and-destination match. A missing destination, no live match, or multiple live matches produces an error listing the relevant candidate IDs. It never chooses the first candidate. Pass a full ID such as `--station "STIF:StopPoint:Q:473921:"` to select a specific quay; explicit StopPoint and StopArea monitoring refs bypass named-station resolution. Ordinary direction labels such as `La Défense` or `Nord` remain supported when they do not resolve to a line.

Live disambiguation requires the configured API key and network access and is used only for candidates without a shared StopArea. It resolves the physical StopPoint only.

### 2. Check Departures
Query next departures for an IDFM stop and optional direction label:
```bash
quai departures --station "STIF:StopArea:SP:42587:" --direction "Nord"
```

The CLI accepts an IDFM `MonitoringRef` (for example,
`STIF:StopArea:SP:42587:` or `STIF:StopPoint:Q:39807:`) as well as a cached
station name. Direct StopArea and StopPoint monitoring refs bypass named-station
resolution. The command resolves the station and optional line before querying
the IDFM stop-monitoring API.

`--line` restricts the API request to the resolved LineRef. Direction filtering
is case-insensitive and matches both direction and destination labels. With an
explicit `--line`, `--direction` is treated as the literal destination; without
it, legacy combined line + destination syntax is parsed by the resolver. Each
row shows the line name or LineRef, destination/direction, expected or aimed
time, and departure platform/status when available. An empty result, including
one produced by direction filtering, prints `No departures found.`

### 3. Shell Autocompletion
Generate shell completion scripts (e.g. for Zsh, Bash, Fish, or PowerShell):
```bash
source <(quai completion zsh)
```

## IDFM API client

The `idfm` package provides access to the **IVTR Requête Unitaire**
stop-monitoring endpoint. It sends the configured key in the `apikey` HTTP
header and requires an IDFM `MonitoringRef` (for example,
`STIF:StopArea:SP:42587:`), rather than a station name:

```go
client := idfm.NewClient(apiKey)
departures, err := client.GetDepartures(ctx, "STIF:StopArea:SP:42587:")
```

An optional IDFM `LineRef` can be supplied as the third argument to restrict the
response to one line. The CLI's `--direction` option instead filters the returned
direction or destination labels locally. The CLI performs station resolution
using the cache before calling this client. Do not commit or log real API keys.

## Configuration

On Linux, `quai` stores its TOML configuration in `~/.config/quai/config.toml`. The configuration contains the Île-de-France Mobilité API key and saved trips. Each trip has an alias for later identification, a starting station, and a direction label:

```toml
api_key = "replace-me"

[[trips]]
alias = "morning trip to work"
start_station = "Gare de Lyon"
direction = "Melun"
```

The config directory is created with owner-only permissions (`0700`), and the config file is written with owner-only permissions (`0600`). Do not commit real API keys.
