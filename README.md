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
