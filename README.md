<img src="docs/logo.svg" width="72" alt="" />

# thynote

An *intelligent* simple notes app for your desktop.

Thanks to rich text support, you can write with headings, checklists, and code blocks, or drop images and files straight into a note. Keep things in folders and link related notes with `@` so you can move between them.

Search by words or meaning when you can't remember exactly what you wrote. Checkboxes appear in Tasks, and ticking one there updates the note too. You can add your schedule so new notes go into the right folder for your class or work.

The assistant can answer questions about your notes, summarise them, or explain a passage you've selected. It can run on your computer with [Ollama](https://ollama.com), or use a cloud provider you choose in Settings.

Your notes are saved on your computer. Back them up, export them as Markdown, or sync between computers over a local network or with a USB drive. No account needed.

The [docs](docs/ARCHITECTURE.md) go into how it all works.

## Build it on your computer

You can skip the build and grab a pre-built binary from the [Actions tab](https://github.com/graphiq/thynote/actions/workflows/build.yml). Open a successful run, scroll down to **Artifacts**, and choose your operating system.

To build it yourself, you'll need [Go](https://go.dev/dl/) (see [go.mod](go.mod) for the version), Node.js 22 LTS with npm, and the [Wails system dependencies](https://wails.io/docs/gettingstarted/installation/).

```sh
git clone https://github.com/graphiq/thynote.git
cd thynote
go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1
wails doctor
wails build -trimpath
```

The built app will be in `build/bin/`. Wails takes care of installing the frontend packages.

On Linux with WebKitGTK 4.1, use `wails build -trimpath -tags webkit2_41`. If you're working on the app, run `wails dev` for live reload.
