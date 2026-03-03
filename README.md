# cc-history-viewer — Claude Code History Viewer

A web viewer for browsing your [Claude Code](https://claude.ai/code) conversation history.
Built with **zero external dependencies** — pure Go standard library only.

![Go Version](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go)
![Zero Dependencies](https://img.shields.io/badge/dependencies-zero-brightgreen)
![License](https://img.shields.io/badge/license-MIT-blue)

## ScreenShots

<!-- Screenshot: web UI overview -->
![Web UI](docs/screenshot_index.png)

<!-- Screenshot: web session detail view -->
![Session detail](docs/screenshot_session.png)

---

## Features

- **Read-only** — Never writes to or modifies your conversation history
- **Web UI** — Serve a local web interface with Markdown rendering and token usage stats
- **Token usage tracking** — See input/output/cache token counts per session and project-wide totals
- **Zero dependencies** — No `go get` required; uses only the Go standard library, including a hand-rolled Markdown renderer

---

## Installation

### Docker (no Go required)

```bash
docker pull ghcr.io/sshomaaa/cc-history-viewer:latest
```

### Using `go install`

```bash
go install github.com/sshomaaa/cc-history-viewer/cmd/cc-history-viewer@latest
```

### Build from source

```bash
git clone https://github.com/sshomaaa/cc-history-viewer.git
cd cc-history-viewer
go build -o cc-history-viewer ./cmd/cc-history-viewer
```

---

## Usage

### Start the web server

```bash
cc-history-viewer

# Custom port
cc-history-viewer --port 3000
```

Then open [http://localhost:8080](http://localhost:8080) in your browser.

---

## Docker Usage

Mount your Claude config directory and start the server:

```bash
docker run --rm \
  -v ~/.config/claude:/root/.config/claude \
  -p 8080:8080 \
  ghcr.io/sshomaaa/cc-history-viewer
```

Then open [http://localhost:8080](http://localhost:8080) in your browser.

**Custom port:**
```bash
docker run --rm \
  -v ~/.config/claude:/root/.config/claude \
  -p 3000:3000 \
  ghcr.io/sshomaaa/cc-history-viewer --port 3000
```

---

## How It Works

`cc-history-viewer` reads your conversation history files directly — no writes, no database, no intermediate storage.

### Config directory

The following locations are checked in order:

| Priority | Path |
|---|---|
| 1 | `$CLAUDE_CONFIG_DIR` (if set) |
| 2 | `~/.config/claude` |
| 3 | `~/.claude` |

### Data files

Each project directory under `<config>/projects/` contains:

- `sessions-index.json` — session metadata index (used when available)
- `*.jsonl` — raw conversation files in JSON Lines format (used as fallback)

---

## License

MIT
