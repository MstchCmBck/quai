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

Initialization also downloads the official IDFM **Référentiel des arrêts : Arrêts** dataset and caches it at `~/.local/cache/quai/stations.json`. The cached names are used for `--station` and `--direction` shell completion; no network request is needed for completion.

The source dataset is available at <https://data.iledefrance-mobilites.fr/explore/dataset/arrets/>.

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
