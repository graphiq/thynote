<img src="docs/logo.svg" width="72" alt="" />

# thynote

A note-taking app that happens to be intelligent: fast, private by default, and it knows what you're doing.

- **File tree** (Ctrl \): nested folders that expand and collapse, with a filter. Drag notes and folders to move them. Right-click, or hover a folder, to create a note or subfolder, rename, or delete. Deleting a folder never deletes its notes; they move up a level. Folders are tinted by depth (right-click › Colour… to choose); notes can wear an icon (right-click › Choose an icon…, or the smiley beside the title). Select several notes with Ctrl/⌘+click or Shift+click to drag, move, delete (one Undo) or ask the assistant about them together.
- **Rich text** (TipTap): headings, lists, checklists, code, links. Formatting appears only when you select text.
- **@ in the assistant too:** "summarise @Lab 3" sends that note with your message (shown as a chip first), so the assistant answers from it directly.
- **Link notes with @:** type @ and a few letters to pick a note (or create one). The chip opens the note, follows renames, and shows struck through if the note is deleted.
- **Media:** drop or paste images, video, audio or any file into a note (or Ctrl K › Add image, video or file). Drag an image or video's right edge to resize. Other files show as a card that opens in their usual app. Files are stored locally next to the database.
- **Context-aware filing.** Add weekly blocks or import `.ics` calendars (Google, Outlook, Apple). A note started during "Data Structures" is filed there, with an undo.
- **Hybrid search** (⌘/Ctrl K): exact words via SQLite FTS5, plus meaning via local embeddings. A word match opens the note at the match; a meaning match just opens it.
- **Find in note** (⌘/Ctrl F): highlights every match, Enter / Shift+Enter to step through.
- **Automatic tasks** (ticking one in Tasks ticks its checkbox in the note, and the other way round) from checkboxes, "TODO", "remember to…", and due dates written in plain language ("friday 5pm", "03/12", "in 3 days").
- **Assistant pane** (⌘/Ctrl J): local (Ollama) or free cloud (Gemini, Groq) models, with an approval gate, limits, undo, and a readable decision log.
- **Local models screen:** download models with progress, see what's in memory live, unload or delete them. thynote starts Ollama when needed and stops it on exit if it started it.
- **Appearance:** pick note and interface fonts (presets or any installed font) and the note text size.
- **Smart features**, each with its trade-off spelled out in Settings:
  - *Folder suggestions from what a note is about* (on by default): local vectors from the search index, no tokens.
  - *Ask about a selection*: select text → Ask → Explain, Summarise, Quiz me or any question; insert the answer below. Sends only the selection, to your assistant's model or an on-device one.
  - *Smarter task extraction* (off by default): after you pause, a model reads only new lines for loosely worded tasks; they're marked as suggestions you can dismiss. Off, on-device, or your assistant's model (with a warning for cloud). Its token use shows in Settings and on the Usage screen.
- **Usage & performance report:** in-app, exportable (Markdown/JSON), and scriptable with `thynote report`.

See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) for the design: diagram, agent safety, evals, failure handling.

## Run

```sh
wails dev            # live development
wails build          # → build/bin/thynote.exe
go test ./...        # unit tests + deterministic evals
```

For private AI, install [Ollama](https://ollama.com) and run:

```sh
ollama pull llama3.2
ollama pull nomic-embed-text
```

For cloud, paste a free key in **Settings**: [Gemini](https://aistudio.google.com/apikey) or [Groq](https://console.groq.com/keys).

## CLI

```sh
thynote report [--days 30] [--json]          # same report as the Usage screen
thynote models [--provider groq]                       # list a provider's models (uses your stored key)
thynote eval [--provider ollama] [--model m] [--trace]  # deterministic evals, + agent evals against a model;
                                                       # --trace prints the full decision log of failed cases
```

## Shortcuts

| | |
|---|---|
| Ctrl K | Find notes, run commands, ask the assistant |
| Ctrl F | Find in the open note |
| Ctrl \ | Show or hide the file tree |
| Ctrl N | New note (filed by current context) |
| Ctrl J | Assistant |
| Ctrl Shift T | Tasks |
| Ctrl , | Settings (also in the ⋯ menu and at the bottom of the file tree) |
| Esc | Close the top layer / back to the note |

## Phases

| Phase | Scope | State |
|---|---|---|
| 1. Foundation | SQLite store, notes, editor, autosave with retry, finder, design system | done |
| 2. Context | Weekly schedule, `.ics` import, auto-filing, filing suggestions | done |
| 3. Tasks | Deterministic extraction, date parsing, task view | done |
| 4. Intelligence | Provider abstraction (Ollama, Gemini, Groq), agent loop, approval gate, limits, undo, decision log | done |
| 5. Semantic search | Local embeddings, background indexer, hybrid ranking | done |
| 6. Observability | Local metrics, report (UI, export, CLI), evals harness | done |
| 7. Your data | Backup and restore, Markdown export and import, version history, backlinks, trash page | done |
| 8. Sync | Your own computers kept in step over the local network or a USB drive: no account, no server, end-to-end encrypted | done |
| 9. Next | Calendar subscriptions by URL (auto-refresh); in-process embeddings (no Ollama needed); sync over the internet | planned |
