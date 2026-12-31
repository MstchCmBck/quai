# quai

`quai` shows the next train, tram, and metro departures for a station in Île-de-France.

## Installation

Go 1.27 or later is required. Build the CLI with:

```bash
go build -o quai
```

## Initialize a provider

Store your Île-de-France Mobilités API key and download the provider's station and line data:

```bash
quai init idfm --api-key YOUR_API_KEY
```

The configuration is saved to `~/.config/quai/config.toml`.

## Show departures

Use the exact station name to see its next departures:

```bash
quai depart "Gallieni - Jonas"
```

```text
Next departures from station Gallieni - Jonas:

Line 🚆RER/Transilien 🔵B:
  🏫 Aéroport Charles de Gaulle ➡️
    09:17:00 ✅ - 🚉 4 - 🚆
    09:25:45 (03:45 🕙) - 🚉 4 - 🚆
  🏫 Saint-Rémy-lès-Chevreuse ➡️
    09:30:00 Canceled ❌ - 🚆
```

## Shell completion

Shell completion is available through `quai completion`. For zsh, add this line to your shell configuration:

```bash
source <(quai completion zsh)
```

## Configuration

API keys are stored per provider. Running `quai init` saves the key and makes that provider active:

```toml
provider = "idfm"

[providers.idfm]
api_key = "your-idfm-key"
```

Each provider has its own `[providers.<name>]` table, so keys stay separate. A legacy top-level `api_key` is read for the active provider (or `idfm` by default) only when that provider has no `[providers.<name>]` table—a present table wins even if its `api_key` is empty—and is rewritten into `[providers.<name>]` on the next save.

## Providers

- `idfm` (Île-de-France Mobilités) is currently available.
- `smmag` (Syndicat mixte des mobilités de l'aire grenobloise) is planned.
