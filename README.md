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

Initialization also downloads the official IDFM **Référentiel des arrêts : Arrêts** and **Périmètre des données temps réel disponibles** datasets and caches the joined station data at `~/.local/cache/quai/stations.json`. The cached names are used for `--station` and `--direction` shell completion; no network request is needed for completion.

The source datasets are available at <https://data.iledefrance-mobilites.fr/explore/dataset/arrets/> and <https://data.iledefrance.fr/explore/dataset/perimetre-des-donnees-temps-reel-disponibles-sur-la-plateforme-dechanges-stif/>.

Station names are resolved from this cache without another network request. Matching ignores case, accents, punctuation, and repeated whitespace. The resolver uses the dataset's `arrid` field to build the PRIM Stop Point identifier `STIF:StopPoint:Q:<arrid>:`; for example, `arrid=473921` becomes `STIF:StopPoint:Q:473921:`.

When several physical stops share a name, pass a line reference with `--direction` to select the StopPoint served by that line. Accepted line references include `STIF:Line::C01742:`, `IDFM:C01742`, and `C01742`:

```bash
quai departures --station "Station name" --direction "STIF:Line::C01742:"
```

The line/stop join uses the real-time perimeter dataset's `line` and `siri_stoppointref` fields, which directly provide PRIM Q StopPoint identifiers. It selects the physical StopPoint served by the line when exactly one candidate remains. Some stations, including Châtelet - Les Halles, still have multiple StopPoints for the same LineRef; in that case the command reports the candidate IDs instead of choosing arbitrarily. Pass a full ID such as `--station "STIF:StopPoint:Q:473921:"` to select a specific stop. Ordinary direction labels remain supported for commands with an unambiguous station name.

### 2. Check Departures
Query next departures for a station and optional direction:
```bash
quai departures --station "Gare de Lyon" --direction "Nord"
```

### 3. Shell Autocompletion
Generate shell completion scripts (e.g. for Zsh, Bash, Fish, or PowerShell):
```bash
source <(quai completion zsh)
```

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
