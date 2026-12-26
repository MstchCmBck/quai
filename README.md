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

When several physical stops share a name, pass a line reference with `--direction` to select the StopPoint served by that line. Accepted line references include `STIF:Line::C01742:`, `IDFM:C01742`, and `C01742`:

```bash
quai departures --station "Station name" --direction "STIF:Line::C01742:"
```

A human-readable line name can be used instead. The resolver uses the cached line referential, so `RER D - Goussainville` resolves the line portion to the corresponding canonical LineRef and retains `Goussainville` as the destination label. Short names such as `D` are disambiguated using the lines served by the selected station.

```bash
quai departures --station "Châtelet - Les Halles" --direction "RER D - Goussainville"
```

If both an ordinary line and a replacement line match a name, the ordinary line is preferred. Multiple ordinary matches produce an ambiguity error listing their LineRefs. The destination suffix is not validated against the stop referential.

The line/stop join uses the real-time perimeter dataset's `line` and `siri_stoppointref` fields, which directly provide PRIM Q StopPoint identifiers. It selects the physical StopPoint served by the line when exactly one candidate remains. Some stations, including Châtelet - Les Halles, still have multiple StopPoints for the same LineRef; in that case the command reports the candidate IDs instead of choosing arbitrarily. Pass a full ID such as `--station "STIF:StopPoint:Q:473921:"` to select a specific stop. Ordinary direction labels such as `La Défense` or `Nord` remain supported when they do not resolve to a line.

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
