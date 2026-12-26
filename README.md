<img src="docs/logo.svg" width="72" alt="" />

# thynote

thynote is a desktop notes app for Windows, macOS, and Linux. It stores notes locally in SQLite and works without an account.

## Features

- Write rich text with checklists, code blocks, images, and file attachments.
- Organize notes in folders, link them with `@`, and search by keyword or meaning.
- Manage checkboxes across notes in the Tasks view. Checking off a task updates the original note.
- Use your schedule to file new notes automatically.
- Ask questions about your notes or summarize a selection with [Ollama](https://ollama.com) or a cloud provider.
- Export notes as Markdown, create backups, or sync over a local network or USB drive.

## Download

Open a successful [GitHub Actions build](https://github.com/graphiq/thynote/actions/workflows/build.yml) and download the artifact for your operating system.

## Build from source

thynote uses Go, Wails, and Preact. See the [architecture overview](docs/ARCHITECTURE.md) for details.

Install [Go](https://go.dev/dl/) (version in [go.mod](go.mod)), Node.js 22 with npm, and the [Wails system dependencies](https://wails.io/docs/gettingstarted/installation/).

```sh
git clone https://github.com/graphiq/thynote.git
cd thynote
go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1
wails doctor
wails build -trimpath
```

Wails installs the frontend dependencies and writes the app to `build/bin/`. On Linux with WebKitGTK 4.1, use `wails build -trimpath -tags webkit2_41`.

Run `wails dev` for live reload or `go test ./internal/...` to run the Go tests.
