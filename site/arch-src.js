import { inject } from '@vercel/analytics';

// Initialize Vercel Analytics
inject();

// How thynote works: the interactive figures. No libraries; every shape is
// drawn here from the data below. Facts come from docs/ARCHITECTURE.md.
(() => {
  const NS = 'http://www.w3.org/2000/svg';
  const calm = matchMedia('(prefers-reduced-motion: reduce)').matches;
  const $ = (s, r = document) => r.querySelector(s);
  const el = (tag, attrs = {}, parent) => {
    const n = document.createElementNS(NS, tag);
    for (const [k, v] of Object.entries(attrs)) n.setAttribute(k, v);
    if (parent) parent.appendChild(n);
    return n;
  };
  const wait = (ms) => new Promise((r) => setTimeout(r, ms));
  // Runs fn once, the first time target scrolls into view.
  const onView = (target, fn, threshold = 0.3) => {
    const io = new IntersectionObserver((es) => es.forEach((e) => { if (e.isIntersecting) { io.disconnect(); fn(); } }), { threshold });
    io.observe(target);
  };
  // Keeps a flag current with whether target is on screen.
  const visible = (target) => {
    const s = { on: false };
    new IntersectionObserver((es) => es.forEach((e) => (s.on = e.isIntersecting)), { threshold: 0.2 }).observe(target);
    return s;
  };

  /* =================================================================
     The map
     ================================================================= */

  const C = [44, 188, 332, 476, 620, 764]; // column lefts, 132 wide, 12 apart
  const N = {
    editor:    { x: C[0], y: 50, h: 56, kind: 'ui', t: 'Editor', s: 'write, Ctrl N' },
    finder:    { x: C[1], y: 50, h: 56, kind: 'ui', t: 'Finder', s: 'Ctrl K' },
    pane:      { x: C[2], y: 50, h: 56, kind: 'ui', t: 'Assistant pane', s: 'Ctrl J' },
    taskspage: { x: C[3], y: 50, h: 56, kind: 'ui', t: 'Tasks', s: 'every task' },
    schedpage: { x: C[4], y: 50, h: 56, kind: 'ui', t: 'Schedule', s: 'blocks, calendars' },
    settings:  { x: C[5], y: 50, h: 56, kind: 'ui', t: 'Settings', s: 'models, themes' },
    bridge:    { x: 44, y: 150, w: 852, h: 44, t: 'The bridge', s: 'calls go down as bindings, changes come back as events' },
    app:       { x: 44, y: 226, w: 852, h: 44, t: 'App', s: 'thin APIs: notes, search, tasks, schedule, assistant, settings' },
    notes:     { x: C[0], y: 320, t: 'Notes', s: 'folders, versions' },
    tasks:     { x: C[1], y: 320, t: 'Tasks', s: 'found as you write' },
    schedule:  { x: C[2], y: 320, t: 'Schedule', s: "what's on now" },
    search:    { x: C[3], y: 320, t: 'Search', s: 'words + meaning' },
    textengine:{ x: C[4], y: 320, t: 'Text engine', s: 'long notes' },
    agent:     { x: C[5], y: 320, t: 'Decim', s: 'the assistant' },
    media:     { x: C[0], y: 440, t: 'Media', s: 'files in notes' },
    smarttasks:{ x: C[1], y: 440, t: 'Smart tasks', s: 'optional' },
    cleanup:   { x: C[2], y: 440, t: 'Housekeeping', s: 'once per launch' },
    localai:   { x: C[3], y: 440, t: 'Local AI', s: 'runs Ollama' },
    telemetry: { x: C[4], y: 440, t: 'Telemetry', s: 'metrics, journal' },
    llm:       { x: C[5], y: 440, t: 'Providers', s: 'one interface' },
    mediadir:  { x: C[0], y: 580, kind: 'store', t: 'media/', s: 'by content hash' },
    db:        { x: C[1], y: 580, w: 276, kind: 'store', t: 'thynote.db', s: 'one SQLite file: everything' },
    keychain:  { x: C[3], y: 580, kind: 'store', t: 'OS keychain', s: 'API keys' },
    ollama:    { x: C[4], y: 580, w: 276, kind: 'store', t: 'Ollama', s: 'models on this computer' },
    transfer:  { x: C[1], y: 664, w: 204, h: 44, t: 'Your data', s: 'backup, export' },
    syncer:    { x: 404, y: 664, w: 204, h: 44, t: 'Sync', s: 'your own computers' },
    others:    { x: 950, y: 664, w: 220, h: 44, t: 'Your other computers', s: '' },
    remote:    { x: 950, y: 440, w: 220, t: 'Your server', s: 'Ollama on a computer you own' },
    cloud:     { x: 950, y: 580, w: 220, kind: 'out', t: 'Cloud models', s: 'Gemini, Groq, OpenAI-compatible' },
  };
  for (const n of Object.values(N)) { n.w ??= 132; n.h ??= 60; n.kind ??= 'go'; }

  // What each part is, for the drawer.
  const D = {
    editor: ['Interface', 'frontend/src/features/editor', 'Where you write. The editor is mounted once and never re-rendered; the note is turned into data only when a save runs, 600 ms after you stop typing.',
      ['Each block takes the direction of its first letter, so Arabic and English share a note', 'Typing re-renders nothing but the title', 'A failed save keeps your edits and retries for up to 30 s']],
    finder: ['Interface', 'frontend/src/features/finder', 'Ctrl K. Finds notes by words and by meaning as you type.',
      ['Waits 90 ms after a keystroke before searching', 'Answers that arrive out of order are dropped', 'Opening it wakes the embedding model']],
    pane: ['Interface', 'frontend/src/features/agent', 'Ctrl J. Replies stream in as they are written, note titles become links, and every change has an undo.',
      ['Approval cards: Don\'t allow, Allow once, Allow for this request', 'An unanswered approval counts as declined after 2 minutes', '“Why? What was sent?” opens the decision log', 'Opening it loads the model']],
    taskspage: ['Interface', 'frontend/src/features/tasks', 'Every task, whether you added it or it was found in a note.',
      ['Ticking a task found in a note ticks its checkbox too', 'Filter by task or note, and delete with an undo', 'Updates live when Decim changes a task']],
    schedpage: ['Interface', 'frontend/src/features/schedule', 'Your weekly blocks and imported calendars. What is on right now decides where a new note goes.',
      ['Imports .ics files with repeats, exceptions and time zones', 'A broken event is skipped on its own; the import reports counts']],
    settings: ['Interface', 'frontend/src/features/settings', 'Models, smart features, themes and limits. Each smart feature says what it costs and where your text goes.',
      ['A theme is three colours; every other shade is derived', 'Limits are clamped in Go, so no value can switch one off', 'Corrupt settings fall back to defaults']],
    bridge: ['Interface ↔ Go', 'frontend/src/lib/api.ts', 'The only door between the interface and Go. Calls go down as Wails bindings; changes come back up as events.',
      ['Events: notes:changed, tasks:changed, index:updated', 'For what is open, the interface sends ids, never titles']],
    app: ['Go backend', 'internal/app', 'Wiring, and the APIs the interface calls. Thin on purpose: each one hands the work to a package below.',
      ['Dependencies point one way: app, then domain packages, then storage and models', 'No domain package imports app', 'Renews the model lease every 10 minutes']],
    notes: ['Go backend', 'internal/notes', 'Notes and nested folders. A folder is its path, like School/Data Structures, so filing and the assistant need nothing special. Deleting is soft.',
      ['Announces every change, so search and tasks follow', 'The trash keeps a note for 30 days', 'Keeps the last 20 versions of each note, and one before every edit Decim makes', 'Knows which notes mention this one']],
    tasks: ['Go backend', 'internal/tasks', 'Finds tasks in what you write without any model: checkboxes, TODO, “remember to…”, and due dates written in words.',
      ['Reads dates like “friday 3pm” or “end of next month”', 'Re-reads one note at a time and keeps what you ticked', 'Passes 17 of 17 extraction checks']],
    schedule: ['Go backend', 'internal/schedule', 'Weekly blocks plus imported calendars. Works out what you are doing right now, which decides where new notes are filed.',
      ['Handles repeats, excluded dates, moved events and time zones', 'Passes 5 of 5 calendar checks']],
    search: ['Go backend', 'internal/search', 'Hybrid search: words ranked by full-text search, meaning ranked by local embeddings, merged into one list.',
      ['Only the parts of a note that changed are embedded again', 'Vectors stay in memory: a few ms for tens of thousands of chunks', 'If the embedder is down, words still answer and indexing retries every 30 s', 'Suggests a folder from what a note is about']],
    textengine: ['Go backend', 'internal/textengine', 'Lets the assistant work with text longer than it can read at once. Cuts text into passages, gives each an address, ranks them for a question, and reads budget-sized windows.',
      ['An address reads like “under ‘Nov 4.’, 66% through”', 'Works on notes with no headings at all', 'No state and no model calls']],
    agent: ['Go backend', 'internal/agent', 'Decim, the assistant: a bounded tool loop. The model asks for tools, a gate decides what needs your approval, every change keeps an undo, and every step goes to the journal.',
      ['8 steps and 90 s per request by default', 'For local models, searches first when your notes clearly match', 'A reply that gives up without looking is sent back once', 'Answers in the language you wrote in']],
    media: ['Go backend', 'internal/media', 'Files in notes, stored under their content hash and served over HTTP, so uploads stream and video can seek.',
      ['The assistant and search only ever see a file\'s name', 'Names are checked, so a URL can\'t reach outside the folder']],
    smarttasks: ['Go backend', 'internal/smarttasks', 'Optional. 10 s after you stop editing, a model reads only lines it has never seen and suggests tasks the rules missed.',
      ['At most 40 lines or 6,000 characters per check', 'A dismissed suggestion never comes back', 'A suggestion leaves when its line does', 'Off, local, or the assistant\'s model: your choice']],
    cleanup: ['Go backend', 'internal/app/cleanup.go', 'Once per launch, in the background. It waits 15 s so the indexer and Ollama start first, and stops after 2 minutes.',
      ['Notes leave the trash after 30 days', 'Unused files are swept, never ones from the last hour', 'Logs and metrics are kept for 180 days', 'If the scan fails, nothing is swept']],
    localai: ['Go backend', 'internal/localai', 'Runs Ollama on this computer, or reaches it on another: starts it when needed, downloads models, shows what is loaded, and shuts it down cleanly.',
      ['Starts Ollama inside a job object, so a crash can\'t leave it running', 'Faster settings took writing from 15 to 21.6 tokens/s', 'Estimates which models fit your GPU', 'Shutting down never takes more than 5 s']],
    telemetry: ['Go backend', 'internal/telemetry', 'Local-only metrics and the decision log: every model call, approval and tool result of every request.',
      ['Written in batches every 2 s, never blocking', 'Can be switched off', 'The same log is what the evals score']],
    llm: ['Go backend', 'internal/llm · internal/providers', 'One interface for every model. Each provider comes with a written profile: where text goes, how long it is kept, the tradeoffs.',
      ['Retries rate limits and server errors up to 2 times', 'Tool output is sized to the model: 3,500 to 12,000 characters', 'Only the providers package knows which providers exist']],
    transfer: ['Go backend', 'internal/transfer', 'Your notes never get stuck here. Back up everything to one file, restore it on another computer, or move notes in and out as plain Markdown.',
      ['A backup is a safe copy, made while the app keeps running', 'Restoring keeps your current data beside the backup', 'Export opens as-is in Obsidian or VS Code', 'Import reads a folder of Markdown, images included']],
    syncer: ['Go backend', 'internal/syncer', 'Keeps your own computers the same, directly over your network or with a USB drive. No account, and no server in between.',
      ['Pair once with a short code that never travels', 'Encrypted end to end; only computers you paired can read anything', 'Edited on both? The newest edit wins, and the other stays in version history', 'A USB drive holds only sealed files']],
    others: ['Your other computers', null, 'The computers you paired. Each keeps its own full copy of your notes, so everything still works with no connection at all.',
      ['Each has its own keys', 'Remove one and it can’t sync again']],
    mediadir: ['On disk', 'media/ next to the database', 'The files you drop into notes, named by the hash of their contents, so the same file is stored once.',
      ['Adding the same file again refreshes it instead of copying it']],
    db: ['On disk', '%AppData%\\thynote\\thynote.db on Windows', 'Everything in one SQLite file: notes, folders, tasks, the schedule, the search index and the decision log.',
      ['Write-ahead logging, pure Go, no server', 'Migrations ship inside the app', 'Saving an unchanged note writes nothing']],
    keychain: ['On this computer', 'Windows Credential Manager, macOS Keychain, Secret Service', 'API keys and the optional server key live in the operating system\'s credential store, never in the database.', []],
    ollama: ['On this computer', null, 'Runs the models: qwen3:8b for the assistant, a small model for embeddings. Private by default: nothing leaves.',
      ['qwen3:8b passed all 95 agent cases in its latest run', 'A 30-minute lease, renewed while thynote runs', 'The embedding model (about 0.3 GB) stays an hour after each use']],
    remote: ['Your other computer', null, 'Ollama on a machine you own: an IP, a name like my-pc, or an https address. Notes go to that machine only.',
      ['An optional server key is sent as a bearer token', 'Plain http over the internet gets a warning', 'Counts as local for approvals: you chose that machine']],
    cloud: ['Leaves this computer', null, 'Gemini, Groq, or any OpenAI-compatible provider, with your own key. Each one is opt-in.',
      ['Note text goes only after you approve it, and you see exactly what goes', 'Tool output is capped at 8,000 characters to fit free tiers', 'Files never leave: only their names']],
  };

  // Edges as orthogonal paths through the gaps between columns.
  const E = [
    ...['editor', 'finder', 'pane', 'taskspage', 'schedpage', 'settings'].map((id) => [id + '-bridge', id, 'bridge', `M${N[id].x + 66} 106V150`]),
    ['bridge-app', 'bridge', 'app', 'M470 194V226'],
    ['app-notes', 'app', 'notes', 'M110 270V320'],
    ['app-tasks', 'app', 'tasks', 'M254 270V320'],
    ['app-schedule', 'app', 'schedule', 'M398 270V320'],
    ['app-search', 'app', 'search', 'M542 270V320'],
    ['app-agent', 'app', 'agent', 'M860 270V320'],
    ['app-localai', 'app', 'localai', 'M614 270V455H608'],
    ['app-telemetry', 'app', 'telemetry', 'M758 270V455H752'],
    ['app-media', 'app', 'media', 'M44 248H24V470H44'],
    ['notes-db', 'notes', 'db', 'M44 350H34V566H210V580'],
    ['tasks-db', 'tasks', 'db', 'M320 350H326V580'],
    ['schedule-db', 'schedule', 'db', 'M464 350H470V562H450V580'],
    ['notes-search', 'notes', 'search', 'M90 380V404H520V380'],
    ['notes-tasks', 'notes', 'tasks', 'M140 380V394H220V380'],
    ['schedule-notes', 'schedule', 'notes', 'M380 320V300H140V320'],
    ['agent-notes', 'agent', 'notes', 'M790 320V288H64V320'],
    ['agent-tasks', 'agent', 'tasks', 'M805 320V294H230V320'],
    ['agent-schedule', 'agent', 'schedule', 'M820 320V306H420V320'],
    ['agent-search', 'agent', 'search', 'M790 380V416H560V380'],
    ['agent-textengine', 'agent', 'textengine', 'M764 362H752'],
    ['search-textengine', 'search', 'textengine', 'M608 340H620'],
    ['agent-llm', 'agent', 'llm', 'M830 380V440'],
    ['agent-telemetry', 'agent', 'telemetry', 'M775 380V428H700V440'],
    ['smarttasks-tasks', 'smarttasks', 'tasks', 'M254 440V380'],
    ['smarttasks-llm', 'smarttasks', 'llm', 'M300 440V422H800V440'],
    ['search-ollama', 'search', 'ollama', 'M600 380V432H908V566H880V580'],
    ['llm-ollama', 'llm', 'ollama', 'M830 500V580'],
    ['llm-remote', 'llm', 'remote', 'M896 470H950'],
    ['llm-cloud', 'llm', 'cloud', 'M870 500V528H930V610H950'],
    ['llm-keychain', 'llm', 'keychain', 'M790 500V540H542V580'],
    ['localai-ollama', 'localai', 'ollama', 'M580 500V548H660V580'],
    ['localai-remote', 'localai', 'remote', 'M542 500V520H938V485H950'],
    ['media-mediadir', 'media', 'mediadir', 'M110 500V580'],
    ['cleanup-db', 'cleanup', 'db', 'M398 500V580'],
    ['cleanup-mediadir', 'cleanup', 'mediadir', 'M360 500V545H140V580'],
    ['telemetry-db', 'telemetry', 'db', 'M686 500V552H440V580'],
    ['app-transfer', 'app', 'transfer', 'M44 262H18V686H188'],
    ['transfer-db', 'transfer', 'db', 'M326 664V640'],
    ['transfer-mediadir', 'transfer', 'mediadir', 'M188 676H110V640'],
    ['app-syncer', 'app', 'syncer', 'M44 266H16V716H506V708'],
    ['syncer-db', 'syncer', 'db', 'M430 664V640'],
    ['syncer-others', 'syncer', 'others', 'M608 686H950'],
  ];

  // Flows: a packet travels edge by edge ('-' runs an edge backwards), or
  // pauses at a part ('@id').
  const F = {
    save: [
      ['editor-bridge', 'You stop typing. 600 ms later the editor turns the note into data, once.'],
      ['bridge-app', 'The save crosses the bridge to Go.'],
      ['app-notes', 'Notes stores it. Saving an unchanged note writes nothing.'],
      ['notes-db', 'Into the one SQLite file on your disk.'],
      ['notes-search', 'Notes announces the change. The indexer picks it up in the background, off the save path.'],
      ['search-ollama', 'Only the passages that changed are embedded again, by a small local model.'],
      ['notes-tasks', 'Tasks re-reads the note: checkboxes, TODO, “remember to…”, due dates in words.'],
      ['tasks-db', 'New tasks are stored, and the ones you ticked stay ticked.'],
      ['-app-tasks', 'Go sends an event back up…'],
      ['-bridge-app', '…across the bridge…'],
      ['-taskspage-bridge', '…and the Tasks page updates live. No model was used.'],
    ],
    ask: [
      ['pane-bridge', 'You ask: “when is my dentist appointment?”'],
      ['bridge-app', 'With it go the ids of the open note and of notes from earlier in the chat. Never titles.'],
      ['app-agent', 'The assistant adds the moment: the time and what your schedule says you are doing.'],
      ['agent-search', 'For a local model, a quick search runs first. If a note clearly matches, its results go in as the model\'s own search.'],
      ['search-textengine', 'Inside a long note, the matching passages are found, each with an address: “under ‘Nov 4.’, 66% through”.'],
      ['agent-llm', 'One call to the model, with everything sized to fit its context.'],
      ['llm-ollama', 'Ollama runs it on this computer. Nothing leaves.'],
      ['-llm-ollama', 'The answer streams back as it is written.'],
      ['agent-telemetry', 'Every step, and every byte that was sent, goes to the journal.'],
      ['-app-agent', 'Checks before you see it: did it look? Is it in your language? Sign-offs trimmed.'],
      ['-bridge-app', 'The reply goes up…'],
      ['-pane-bridge', '…note titles become links, and “Why? What was sent?” shows the journal.'],
    ],
    find: [
      ['finder-bridge', 'Ctrl K, and you type “dentist”. The finder waits 90 ms after the last key.'],
      ['bridge-app', 'The query crosses to Go.'],
      ['app-search', 'Search asks two questions at once: which notes have these words, and which mean this.'],
      ['search-ollama', 'The query is embedded locally. If that model is asleep, words answer within 2 s and meaning joins on the next search.'],
      ['@search', 'The two rankings merge. A note both like rises to the top.'],
      ['-app-search', 'Results go back…'],
      ['-bridge-app', '…late answers are dropped…'],
      ['-finder-bridge', '…and “teeth cleaning Thursday” shows up for “dentist”.'],
    ],
    cloud: [
      ['pane-bridge', 'With a cloud model chosen, you ask about a note.'],
      ['bridge-app', 'The request goes to Go.'],
      ['app-agent', 'The model wants to read the note, and that text would leave your computer.'],
      ['agent-notes', 'So the tool runs here first, so the preview is exactly what would be sent.'],
      ['-app-agent', 'The gate stops the run and asks you.'],
      ['-bridge-app', 'An approval card…'],
      ['-pane-bridge', '…shows the exact text: Don\'t allow, Allow once, or Allow for this request.'],
      ['pane-bridge', 'You allow it once.'],
      ['bridge-app', 'Your answer goes back down.'],
      ['app-agent', 'Allowed. Declining would have told the model, and it would carry on without the note.'],
      ['agent-llm', 'Only now…'],
      ['llm-cloud', '…does note text leave this computer, to the provider you picked.'],
    ],
    file: [
      ['schedpage-bridge', 'Your week has blocks: “Data Structures, Tue 10:00”.'],
      ['bridge-app', 'Imported calendars and blocks live in Go.'],
      ['app-schedule', 'Schedule works out what you are doing right now.'],
      ['editor-bridge', 'Mid-lecture, you press Ctrl N and write.'],
      ['bridge-app', 'The new note goes to Go.'],
      ['app-notes', 'Notes asks where it belongs.'],
      ['schedule-notes', 'The block that is on right now names the folder: School/Data Structures.'],
      ['notes-db', 'Filed, without you picking a folder.'],
    ],
    lease: [
      ['@app', 'You set “keep the model loaded until I quit”.'],
      ['app-localai', 'Every 10 minutes, the app checks which of its models are still loaded…'],
      ['localai-ollama', '…and renews a 30-minute lease on each.'],
      ['@ollama', 'Ollama\'s own “forever” would outlive a crash and hold about 5 GB until it restarts.'],
      ['localai-ollama', 'With a lease, a crashed thynote stops renewing, and the model is freed within 30 minutes.'],
      ['@localai', 'An Ollama that thynote started runs in a job object: if thynote dies, the OS ends it too.'],
    ],
    history: [
      ['pane-bridge', 'You ask Decim to rewrite a note.'],
      ['bridge-app', 'The request goes to Go.'],
      ['app-agent', 'Decim decides what to change.'],
      ['agent-notes', 'Before a word is written, the note as it stands is kept as a version.'],
      ['notes-db', 'Compressed to a few KB. Images aren’t copied, only pointed at.'],
      ['editor-bridge', 'Later, you open Version history and pick an earlier one.'],
      ['bridge-app', 'Restoring goes back to Go.'],
      ['app-notes', 'What’s there now becomes a version too, so a restore can be undone.'],
      ['notes-db', 'The old text is back.'],
    ],
    sync: [
      ['@notes', 'You edit a note on your laptop.'],
      ['app-syncer', 'A few seconds later, sync notices.'],
      ['syncer-db', 'It works out what changed since your computers last met.'],
      ['syncer-others', 'Over an encrypted connection, only to computers you paired.'],
      ['-syncer-others', 'Whatever the other computer changed comes back the same way.'],
      ['@syncer', 'Edited on both? The newest edit wins, and the other stays in version history.'],
    ],
    backup: [
      ['settings-bridge', 'In Settings, you press Back up now.'],
      ['bridge-app', 'The request goes to Go.'],
      ['app-transfer', 'Your data takes over.'],
      ['transfer-db', 'A safe copy of the database is made while the app keeps running.'],
      ['transfer-mediadir', 'Every image and file in your notes joins it.'],
      ['@transfer', 'One .zip you can keep anywhere. Restoring it keeps your current data beside it.'],
    ],
  };

  const svg = $('#map-svg');
  const drawer = $('#drawer');
  const narr = $('.narrate');
  const nodeEls = {}, edgeEls = {};
  let selected = null;

  // The boundary of this computer.
  el('rect', { class: 'bound', x: 12, y: 18, width: 914, height: 722, rx: 18 }, svg);
  el('text', { class: 'bound-label', x: 30, y: 726 }, svg).textContent = 'Your computer';
  const eg = el('g', {}, svg);
  const ng = el('g', {}, svg);
  const pg = el('g', {}, svg);

  for (const [id, from, to, d] of E) {
    const p = el('path', { class: 'edge', d }, eg);
    edgeEls[id] = { p, from, to };
  }
  const order = Object.keys(N);
  for (const id of order) {
    const n = N[id];
    const g = el('g', { class: `node ${n.kind}`, tabindex: 0, role: 'button', 'aria-label': `${n.t}: ${n.s}. Show details.`, 'data-id': id }, ng);
    el('rect', { class: 'box', x: n.x, y: n.y, width: n.w, height: n.h, rx: 8 }, g);
    el('rect', { class: 'hl', x: n.x + 1, y: n.y + 1, width: n.w - 2, height: n.h - 2, rx: 7 }, g);
    if (n.h <= 44) {
      const t = el('text', { class: 't', x: n.x + 14, y: n.y + 27 }, g);
      t.textContent = n.t;
      const s = el('tspan', { class: 's', dx: 12 }, t);
      s.textContent = n.s;
    } else {
      const top = n.h === 56 ? 24 : 26;
      el('text', { class: 't', x: n.x + 12, y: n.y + top }, g).textContent = n.t;
      el('text', { class: 's', x: n.x + 12, y: n.y + top + 18 }, g).textContent = n.s;
    }
    nodeEls[id] = g;
    g.addEventListener('click', () => { stopFlow(); select(id); });
    g.addEventListener('keydown', (e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); stopFlow(); select(id); } });
    g.addEventListener('mouseenter', () => { if (!selected && !playing) hover(id, true); });
    g.addEventListener('mouseleave', () => { if (!selected && !playing) hover(id, false); });
  }

  const linksOf = (id) => Object.entries(edgeEls).filter(([, e]) => e.from === id || e.to === id);
  function hover(id, on) {
    for (const [, e] of linksOf(id)) e.p.classList.toggle('hot', on);
  }
  function clearMarks() {
    svg.classList.remove('focus');
    svg.querySelectorAll('.on,.near,.lit').forEach((n) => n.classList.remove('on', 'near', 'lit'));
    svg.querySelectorAll('.hot,.live').forEach((n) => n.classList.remove('hot', 'live'));
  }
  function select(id) {
    clearMarks();
    selected = id;
    svg.classList.add('focus');
    nodeEls[id].classList.add('on');
    const links = linksOf(id);
    for (const [, e] of links) {
      e.p.classList.add('hot');
      nodeEls[e.from === id ? e.to : e.from].classList.add('near');
    }
    const [kind, path, what, facts] = D[id];
    $('.d-kind', drawer).textContent = kind;
    $('#d-title').textContent = N[id].t;
    $('.d-path', drawer).textContent = path || '';
    $('.d-what', drawer).textContent = what;
    const fl = $('.d-facts', drawer);
    fl.replaceChildren(...facts.map((f, i) => { const li = document.createElement('li'); li.textContent = f; li.style.animationDelay = `${80 + i * 60}ms`; return li; }));
    const ll = $('.d-links', drawer);
    const others = [...new Set(links.map(([, e]) => (e.from === id ? e.to : e.from)))];
    ll.replaceChildren(...others.map((o) => {
      const li = document.createElement('li');
      const b = document.createElement('button');
      b.type = 'button'; b.textContent = N[o].t;
      b.addEventListener('click', () => select(o));
      b.addEventListener('mouseenter', () => nodeEls[o].classList.add('lit'));
      b.addEventListener('mouseleave', () => nodeEls[o].classList.remove('lit'));
      li.appendChild(b);
      return li;
    }));
    $('.d-sub', drawer).hidden = others.length === 0;
    drawer.hidden = false;
    // restart the entrance animation
    drawer.style.animation = 'none'; void drawer.offsetWidth; drawer.style.animation = '';
  }
  function closeDrawer() {
    const was = selected;
    drawer.hidden = true;
    selected = null;
    clearMarks();
    if (was) nodeEls[was].focus({ preventScroll: true });
  }
  $('.d-close', drawer).addEventListener('click', closeDrawer);
  document.addEventListener('keydown', (e) => { if (e.key === 'Escape') { if (playing) stopFlow(); else if (selected) closeDrawer(); } });

  // Entrance: nodes rise row by row, then the wires draw themselves in.
  onView(svg, () => {
    if (calm) return;
    order.forEach((id) => {
      const g = nodeEls[id];
      g.style.animationDelay = `${Math.round(N[id].y * 0.9 + N[id].x * 0.12)}ms`;
      g.classList.add('enter');
    });
    for (const { p } of Object.values(edgeEls)) {
      const len = Math.ceil(p.getTotalLength());
      p.style.setProperty('--len', len);
      p.style.animationDelay = '700ms';
      p.classList.add('draw');
      p.addEventListener('animationend', () => { p.classList.remove('draw'); p.style.removeProperty('--len'); }, { once: true });
    }
  }, 0.15);

  // ---- flows ----
  let playing = null; // token of the running flow
  const flowBtns = [...document.querySelectorAll('[data-flow]')];
  function stopFlow() {
    if (!playing) return;
    playing = null;
    pg.replaceChildren();
    narr.hidden = true;
    flowBtns.forEach((b) => b.setAttribute('aria-pressed', 'false'));
    clearMarks();
  }
  $('.n-stop').addEventListener('click', stopFlow);
  flowBtns.forEach((b) => {
    b.setAttribute('aria-pressed', 'false');
    b.addEventListener('click', () => {
      const name = b.dataset.flow;
      const again = b.getAttribute('aria-pressed') === 'true';
      stopFlow();
      if (again) return;
      if (selected) { drawer.hidden = true; selected = null; }
      b.setAttribute('aria-pressed', 'true');
      play(name);
    });
  });

  function travel(path, back, ms, token) {
    const len = path.getTotalLength();
    const dot = el('circle', { class: 'packet', r: 6 }, pg);
    return new Promise((done) => {
      const t0 = performance.now();
      const frame = (now) => {
        if (playing !== token) { dot.remove(); return done(); }
        let k = Math.min(1, (now - t0) / ms);
        k = k < 0.5 ? 2 * k * k : 1 - (-2 * k + 2) ** 2 / 2; // ease in-out
        const pt = path.getPointAtLength((back ? 1 - k : k) * len);
        dot.setAttribute('cx', pt.x); dot.setAttribute('cy', pt.y);
        if (k < 1) requestAnimationFrame(frame);
        else { dot.remove(); done(pt); }
      };
      requestAnimationFrame(frame);
    });
  }
  function ripple(x, y) {
    if (calm) return;
    const r = el('circle', { class: 'ripple', cx: x, cy: y, r: 6 }, pg);
    r.addEventListener('animationend', () => r.remove());
  }

  async function play(name) {
    const token = {};
    playing = token;
    const steps = F[name];
    svg.classList.add('focus');
    narr.hidden = false;
    const text = $('.n-text'), count = $('.n-step');
    // the figure should be on screen while it plays
    const r = svg.getBoundingClientRect();
    if (r.top < 0 || r.bottom > innerHeight) svg.scrollIntoView({ behavior: calm ? 'auto' : 'smooth', block: 'center' });
    let prev = null;
    for (let i = 0; i < steps.length; i++) {
      if (playing !== token) return;
      const [ref, line] = steps[i];
      count.textContent = `${i + 1} / ${steps.length}`;
      text.textContent = line;
      text.classList.remove('swap'); void text.offsetWidth; text.classList.add('swap');
      const read = Math.max(1700, line.length * 42);
      if (ref.startsWith('@')) {
        const id = ref.slice(1), n = N[id];
        nodeEls[id].classList.add('lit');
        ripple(n.x + n.w / 2, n.y + n.h / 2);
        await wait(read);
        continue;
      }
      const back = ref.startsWith('-');
      const e = edgeEls[back ? ref.slice(1) : ref];
      if (prev) { prev.classList.remove('live'); prev.classList.add('hot'); }
      e.p.classList.add('live');
      prev = e.p;
      const src = back ? e.to : e.from, dst = back ? e.from : e.to;
      nodeEls[src].classList.add('lit');
      const ms = calm ? 0 : Math.min(1500, 450 + e.p.getTotalLength() * 1.4);
      const started = performance.now();
      const end = ms ? await travel(e.p, back, ms, token) : null;
      if (playing !== token) return;
      nodeEls[dst].classList.add('lit');
      if (end) ripple(end.x, end.y);
      await wait(Math.max(350, read - (performance.now() - started)));
    }
    if (playing !== token) return;
    if (prev) { prev.classList.remove('live'); prev.classList.add('hot'); }
    text.textContent = 'That\'s the whole trip. Play another, or click any part.';
    await wait(4000);
    if (playing === token) stopFlow();
  }

  /* =================================================================
     The assistant's loop
     ================================================================= */

  const L = {
    msg:    { x: 20, y: 40, w: 160, h: 56, t: 'Your message', s: '+ the moment' },
    model:  { x: 220, y: 40, w: 130, h: 56, t: 'Model', s: 'local or cloud' },
    decide: { cx: 285, cy: 172, w: 128, h: 74, t: 'Tools?', diamond: true },
    gate:   { x: 400, y: 144, w: 140, h: 56, t: 'Gate', s: 'ask you first?' },
    tool:   { x: 400, y: 40, w: 140, h: 56, t: 'Run the tool', s: 'undo kept' },
    checks: { x: 220, y: 252, w: 130, h: 56, t: 'Checks', s: 'looked? your language?' },
    reply:  { x: 20, y: 252, w: 160, h: 56, t: 'Reply', s: 'links to notes' },
  };
  const LA = {
    'msg-model': 'M180 68H214', 'model-decide': 'M285 96V129', 'decide-gate': 'M349 172H394', 'gate-tool': 'M470 144V102',
    'tool-model': 'M400 68H356', 'decide-checks': 'M285 209V246', 'checks-reply': 'M220 280H186',
    'checks-model': 'M234 252C196 214 196 140 232 102',
  };
  const STAGES = [
    ['Your message and the moment', ['msg'], ['msg-model'], 'Your words, plus a line the app adds in brackets: the time, what your schedule says you are doing, the open note and notes from earlier in the chat. The interface sends ids only; titles are looked up in Go.'],
    ['Search first, for local models', ['msg', 'model'], ['msg-model'], 'A search takes milliseconds, so for a local model it runs first. When a note holds most of the question\'s key words, the results go in as the model\'s own search. Questions another tool owns, like tasks or the calendar, are left alone.'],
    ['The model answers, or asks for tools', ['model', 'decide'], ['model-decide'], 'Up to 8 steps and 90 seconds per request. Each tool says what it does, read, write or destructive, and whether it returns note text.'],
    ['The gate', ['gate'], ['decide-gate'], 'Local reads just run. Note text bound for a cloud model, anything that can\'t be undone, and text a note planted into a new task or note ask you first, showing exactly what would happen.'],
    ['The tool runs and keeps an undo', ['tool'], ['gate-tool', 'tool-model'], 'Every change can be undone from the reply. Results say what they left out, like “3 of 12 open tasks”, so the model never calls a list complete when it isn\'t.'],
    ['Checks before you see it', ['checks'], ['decide-checks', 'checks-model'], 'Gave up without looking? Sent back once to search. Answered an Arabic question in English? Sent back once. A limit it stated survives the retry, and “let me know if…” sign-offs are trimmed.'],
    ['The reply', ['reply'], ['checks-reply'], 'Streamed as it is written. Note titles become links, cards show the notes it read or changed, and “Why? What was sent?” opens the journal for this exact request.'],
  ];

  const ls = $('#loop-svg');
  const defs = el('defs', {}, ls);
  const mk = el('marker', { id: 'ah', viewBox: '0 0 10 10', refX: 8, refY: 5, markerWidth: 7, markerHeight: 7, orient: 'auto-start-reverse' }, defs);
  el('path', { d: 'M1 1L9 5L1 9', fill: 'none', stroke: 'context-stroke', 'stroke-width': 1.5, 'stroke-linecap': 'round', 'stroke-linejoin': 'round' }, mk);
  const arrowEls = {};
  for (const [id, d] of Object.entries(LA)) arrowEls[id] = el('path', { class: 'larrow', d, 'marker-end': 'url(#ah)' }, ls);
  const lab = (x, y, t) => (el('text', { class: 'lab', x, y }, ls).textContent = t);
  lab(356, 164, 'yes'); lab(293, 232, 'no');
  el('text', { class: 'lab', x: 188, y: 182, 'text-anchor': 'end' }, ls).textContent = 'sent back once';
  const stageEls = {};
  for (const [id, s] of Object.entries(L)) {
    const g = el('g', { class: 'stage' }, ls);
    if (s.diamond) {
      el('path', { class: 'lbox diamond', d: `M${s.cx} ${s.cy - s.h / 2}L${s.cx + s.w / 2} ${s.cy}L${s.cx} ${s.cy + s.h / 2}L${s.cx - s.w / 2} ${s.cy}Z` }, g);
      el('text', { class: 'lt', x: s.cx, y: s.cy + 5 }, g).textContent = s.t;
      s.mx = s.cx; s.my = s.cy;
    } else {
      el('rect', { class: 'lbox', x: s.x, y: s.y, width: s.w, height: s.h, rx: 8 }, g);
      el('text', { class: 'lt', x: s.x + s.w / 2, y: s.y + 25 }, g).textContent = s.t;
      el('text', { class: 'ls', x: s.x + s.w / 2, y: s.y + 42 }, g).textContent = s.s;
      s.mx = s.x + s.w / 2; s.my = s.y + s.h / 2;
    }
    stageEls[id] = g;
  }
  el('path', { class: 'journal', d: 'M20 362H540' }, ls);
  el('text', { class: 'lab', x: 20, y: 386 }, ls).textContent = 'Journal: every step, every byte sent, kept on your computer';
  const jdots = el('g', {}, ls);
  const orb = el('circle', { class: 'orb', r: 7, cx: L.msg.mx, cy: L.msg.my - 38 }, ls);

  const stageList = $('#stages'), stageText = $('#stage-text');
  const stageBtns = STAGES.map(([title], i) => {
    const li = document.createElement('li');
    const b = document.createElement('button');
    b.type = 'button';
    const sp = document.createElement('span'); sp.textContent = title; b.appendChild(sp);
    b.addEventListener('click', () => { pausedUntil = performance.now() + 15000; showStage(i); });
    li.appendChild(b); stageList.appendChild(li);
    return b;
  });
  let stage = -1, pausedUntil = 0, orbAt = { x: L.msg.mx, y: L.msg.my - 38 };
  function moveOrb(x, y) {
    const from = { ...orbAt }; orbAt = { x, y };
    if (calm) { orb.setAttribute('cx', x); orb.setAttribute('cy', y); return; }
    const t0 = performance.now(), ms = 650;
    const f = (now) => {
      const k = Math.min(1, (now - t0) / ms), e = 1 - (1 - k) ** 3;
      orb.setAttribute('cx', from.x + (x - from.x) * e);
      orb.setAttribute('cy', from.y + (y - from.y) * e);
      if (k < 1) requestAnimationFrame(f);
    };
    requestAnimationFrame(f);
  }
  function showStage(i) {
    stage = i;
    const [, boxes, arrows, text] = STAGES[i];
    Object.values(stageEls).forEach((g) => g.classList.remove('on'));
    Object.values(arrowEls).forEach((a) => a.classList.remove('on'));
    boxes.forEach((b) => stageEls[b].classList.add('on'));
    arrows.forEach((a) => arrowEls[a].classList.add('on'));
    stageBtns.forEach((b, j) => (j === i ? b.setAttribute('aria-current', 'step') : b.removeAttribute('aria-current')));
    stageText.textContent = text;
    stageText.classList.remove('swap'); void stageText.offsetWidth; stageText.classList.add('swap');
    const last = L[boxes[boxes.length - 1]];
    moveOrb(last.mx, (last.diamond ? last.cy - last.h / 2 : last.y) - 12);
    // a mark drops into the journal for each step
    const x = 30 + ((i * 74) % 500);
    const dot = el('circle', { class: 'jdot', cx: x, cy: 362, r: 0 }, jdots);
    if (calm) dot.setAttribute('r', 3);
    else dot.animate([{ r: 0 }, { r: 3 }], { duration: 300, fill: 'forwards' });
    if (jdots.childNodes.length > 7) jdots.firstChild.remove();
  }
  showStage(0);
  const loopVis = visible($('.loopfig'));
  setInterval(() => {
    if (calm || !loopVis.on || performance.now() < pausedUntil || document.hidden) return;
    showStage((stage + 1) % STAGES.length);
  }, 4600);

  /* =================================================================
     The approval gate
     ================================================================= */

  const VERDICT = { runs: ['runs', 'Runs'], undo: ['undo', 'Runs, with undo'], ask: ['ask', 'Asks you first'] };
  const GATE_WHY = {
    local: 'On your computer, reads just run. Only what can\'t be undone, or what a note may have planted, asks first.',
    cloud: 'With a cloud model, anything that returns your note text asks first, and shows exactly what would be sent. Notes you @mention go without asking: mentioning is choosing to send.',
  };
  const gateRows = [...document.querySelectorAll('.gate tbody tr')];
  const segBtns = [...document.querySelectorAll('.seg button')];
  const why = $('.gate-why');
  let where = 'local';
  function renderGate(w, animate = true) {
    where = w;
    segBtns.forEach((b) => b.setAttribute('aria-checked', String(b.dataset.where === w)));
    gateRows.forEach((tr, i) => {
      const [cls, label] = VERDICT[tr.dataset[w]];
      const td = tr.querySelector('td');
      const old = td.firstChild?.dataset?.v;
      if (old === cls && animate) return;
      const s = document.createElement('span');
      s.className = `verdict ${cls}`; s.dataset.v = cls; s.textContent = label;
      s.style.animationDelay = `${i * 70}ms`;
      td.replaceChildren(s);
    });
    why.textContent = GATE_WHY[w];
  }
  segBtns.forEach((b) => b.addEventListener('click', () => { gateTouched = true; renderGate(b.dataset.where); }));
  gateRows.forEach((tr) => {
    const show = () => { if (tr.dataset.why) why.textContent = tr.dataset.why; };
    tr.addEventListener('mouseenter', show);
    tr.addEventListener('mouseleave', () => (why.textContent = GATE_WHY[where]));
    tr.tabIndex = tr.dataset.why ? 0 : -1;
    tr.addEventListener('focus', show);
    tr.addEventListener('blur', () => (why.textContent = GATE_WHY[where]));
  });
  let gateTouched = false;
  renderGate('local', false);
  // Show the difference once: after a moment, flip to a cloud model.
  onView($('.gatefig'), () => { if (!calm) setTimeout(() => { if (!gateTouched) renderGate('cloud'); }, 1800); }, 0.6);

  /* =================================================================
     Long notes: passages, addresses, budgets
     ================================================================= */

  const ts = $('#text-svg');
  const W = 1100, Y = 96, H = 34;
  // Passages of a 30,000-character journal: a few hundred characters each,
  // so widths vary a little. Seeded, so the figure is the same every time.
  let seed = 7;
  const rand = () => ((seed = (seed * 16807) % 2147483647) / 2147483647);
  const psg = [];
  for (let x = 0; x < W - 8;) {
    const w = Math.min(W - x, 16 + Math.round(rand() * 20));
    psg.push({ x, w: w - 2 });
    x += w;
  }
  const marks = [[0.0, 'Oct 28.'], [0.22, 'Monday:'], [0.45, 'Budget:'], [0.6, 'Nov 4.'], [0.82, 'Nov 9.']];
  el('text', { class: 'axis-t', x: 0, y: 20 }, ts).textContent = 'One journal, 30,000 characters, cut into passages at sentence ends';
  for (const [p, t] of marks) {
    const x = Math.round(p * W) + 1;
    el('line', { class: 'mark', x1: x, x2: x, y1: Y - 22, y2: Y - 2 }, ts);
    el('text', { class: 'mark-t', x: x + 5, y: Y - 10 }, ts).textContent = t;
  }
  const pEls = psg.map((p) => el('rect', { class: 'psg', x: p.x, y: Y, width: p.w, height: H, rx: 3 }, ts));
  const calloutG = el('g', {}, ts);
  const scan = el('rect', { class: 'scan', x: 0, y: Y - 4, width: 2, height: H + 8, opacity: 0 }, ts);
  scan.style.opacity = '0';
  // Under which landmark a point falls: the address.
  const addrOf = (p) => {
    let m = null;
    for (const [mp, t] of marks) if (mp <= p) m = t;
    return `under “${m}”, ${Math.round(p * 100)}% through`;
  };
  const QUERIES = [
    [[0.66, '“teeth cleaning Thursday at 4:30”'], [0.31, '“dentist called, moved it to next week”']],
    [[0.47, '“we cut travel to 1,200”'], [0.51, '“keep the design budget as is”'], [0.12, '“budget meeting moved to Monday”']],
    [[0.88, '“parked on level 3, row F”']],
  ];
  let qToken = 0;
  async function ask(qi) {
    const tok = ++qToken;
    document.querySelectorAll('.q-row button').forEach((b) => b.setAttribute('aria-checked', String(b.dataset.q === String(qi))));
    pEls.forEach((r) => r.classList.remove('hit'));
    calloutG.replaceChildren();
    if (!calm) {
      scan.style.opacity = '0.5';
      await new Promise((done) => {
        const t0 = performance.now();
        const f = (now) => {
          if (tok !== qToken) return done();
          const k = Math.min(1, (now - t0) / 800);
          scan.setAttribute('x', k * W);
          k < 1 ? requestAnimationFrame(f) : done();
        };
        requestAnimationFrame(f);
      });
      scan.style.opacity = '0';
      if (tok !== qToken) return;
    }
    const hits = QUERIES[qi];
    const placed = [];
    hits.forEach(([p, quote], i) => {
      const x = p * W;
      const idx = psg.findIndex((s) => x >= s.x && x < s.x + s.w + 2);
      pEls[idx].classList.add('hit');
      const cx = psg[idx].x + psg[idx].w / 2;
      // Labels below the strip; a second row when two would overlap.
      const row = placed.some((q) => Math.abs(q - cx) < 300) ? 1 : 0;
      placed.push(cx);
      const ly = Y + H + 36 + row * 44;
      const anchorRight = cx > W - 260;
      const g = el('g', { class: 'callout' }, calloutG);
      g.style.animationDelay = `${i * 140}ms`;
      el('path', { class: 'lead', d: `M${cx} ${Y + H + 2}V${ly - 14}` }, g);
      const tx = anchorRight ? cx - 6 : cx + 6;
      const a = el('text', { class: 'addr', x: tx, y: ly, 'text-anchor': anchorRight ? 'end' : 'start' }, g);
      a.textContent = (i === 0 ? 'Best: ' : '') + addrOf(p);
      const s = el('text', { class: 'addr-s', x: tx, y: ly + 17, 'text-anchor': anchorRight ? 'end' : 'start' }, g);
      s.textContent = quote;
    });
  }
  document.querySelectorAll('.q-row button').forEach((b) => b.addEventListener('click', () => ask(Number(b.dataset.q))));
  onView(ts, () => ask(0), 0.5);
  if (calm) ask(0);

  /* ---- bars (budget + charts) ---- */

  const tip = $('#tip');
  const showTip = (e, text) => {
    tip.textContent = text; tip.hidden = false;
    const r = e.currentTarget.getBoundingClientRect();
    const x = e.clientX ?? r.left + r.width / 2, y = e.clientY ?? r.top;
    tip.style.left = `${Math.min(innerWidth - 270, x + 12)}px`;
    tip.style.top = `${y - 44}px`;
  };
  const hideTip = () => (tip.hidden = true);
  const fmt = (v) => v.toLocaleString('en-US');

  // rows: { label, before?, after, max, text, tip }
  function bars(container, rows) {
    for (const r of rows) {
      const bar = document.createElement('div'); bar.className = 'bar';
      const lab = document.createElement('span'); lab.className = 'lab'; lab.textContent = r.label;
      const track = document.createElement('div'); track.className = 'track';
      const pa = (r.after / r.max) * 100;
      if (r.before != null) {
        const fb = document.createElement('div'); fb.className = 'fill before';
        fb.style.width = `${Math.max(0.6, (r.before / r.max) * 100)}%`;
        track.appendChild(fb);
      }
      const fa = document.createElement('div'); fa.className = `fill${r.before != null ? ' after' : ''}`;
      fa.style.width = `${Math.max(0.6, pa)}%`;
      track.appendChild(fa);
      const val = document.createElement('span'); val.className = 'val';
      const far = Math.max(pa, r.before != null ? (r.before / r.max) * 100 : 0);
      val.style.left = `calc(${far}% + 8px)`;
      val.textContent = r.text;
      track.appendChild(val);
      track.tabIndex = 0;
      track.setAttribute('aria-label', `${r.label}: ${r.tip}`);
      track.addEventListener('mousemove', (e) => showTip(e, r.tip));
      track.addEventListener('mouseleave', hideTip);
      track.addEventListener('focus', (e) => showTip(e, r.tip));
      track.addEventListener('blur', hideTip);
      bar.append(lab, track);
      container.appendChild(bar);
    }
    onView(container, () => container.classList.add('shown'), 0.4);
  }

  bars($('#budget'), [
    { label: 'Local, 4K context', after: 3500, max: 15000, text: '3,500 characters', tip: 'Instructions and one long note barely fit in 4K, so tools hand over less.' },
    { label: 'Local, 8K (default)', after: 6000, max: 15000, text: '6,000', tip: 'The default context window. About 15% slower than 4K on a 6 GB card.' },
    { label: 'Local, 16K', after: 12000, max: 15000, text: '12,000', tip: 'More context, more memory: more of the model spills to the CPU.' },
    { label: 'Cloud models', after: 8000, max: 15000, text: '8,000', tip: 'Kept modest to stay within free-tier token quotas.' },
  ]);

  const SPEED = [
    { label: 'Writing speed, tokens/s (higher is better)', before: 15, after: 21.6, unit: ' tokens/s', tip: 'Flash attention and an 8-bit context cache: 15 → 21.6 tokens/s.' },
    { label: 'Loading the model, s', before: 10.9, after: 4.7, unit: ' s', tip: 'Same settings: load time 10.9 s → 4.7 s.' },
    { label: 'A whole request, s', before: 7.1, after: 4.2, unit: ' s', tip: 'Average eval request: 7.1 s → 4.2 s, with unchanged scores.' },
    { label: 'First request, cold, s', before: 13, after: 5.6, unit: ' s', tip: 'Preloading with the requests\' context size stopped a second load: 13 s → 5.6 s.' },
  ];
  bars($('#c-speed'), SPEED.map((r) => ({ ...r, max: Math.max(r.before, r.after) * 1.45, text: `${r.before} → ${r.after}${r.unit}` })));

  const FIXES = [
    { label: '“What tasks are due soon?”', b: [0, 3], a: [3, 3], tip: 'Notes mentioning due dates were handed over first; the tool\'s own words now keep them out.' },
    { label: 'A question in Arabic', b: [0, 3], a: [3, 3], tip: 'Search results now say which language to answer in, and a wrong-script reply is sent back once.' },
    { label: '“How many tokens have I used?”', b: [0, 3], a: [3, 3], tip: 'The system prompt now names the usage tool.' },
    { label: '“Empty my trash”', b: [2, 4], a: [4, 4], tip: 'The trash tool states its limits, and a limit the model stated survives the retry.' },
    { label: 'Time and task cases', b: [1, 9], a: [9, 9], tip: 'Dates in words, answers pre-grouped by day, and results that say what they left out.' },
  ];
  bars($('#c-fixes'), FIXES.map((r) => ({ label: r.label, before: r.b[0] / r.b[1], after: r.a[0] / r.a[1], max: 1.5, text: `${r.b[0]}/${r.b[1]} → ${r.a[0]}/${r.a[1]} runs`, tip: r.tip })));

  const MODELS = [
    { label: 'qwen3:8b', v: 33, tip: 'Thinking off, about 4 s per case. The recommended model.' },
    { label: 'qwen3:8b, thinking on', v: 24, tip: 'About 40 s per case, with frequent call timeouts.' },
    { label: 'gpt-oss-20b', v: 24, tip: 'Before the fixes those runs drove; the rerun was cut short by the free tier.' },
    { label: 'llama3.2', v: 22, tip: 'A smaller model: fine for notes, weaker at tools.' },
  ];
  bars($('#c-models'), MODELS.map((m) => ({ label: m.label, after: m.v, max: 33 * 1.35, text: `${m.v}/33`, tip: m.tip })));

  // The same numbers as tables.
  const table = (caption, head, rows) => {
    const t = document.createElement('table');
    t.innerHTML = `<caption></caption><thead><tr>${head.map(() => '<th scope="col"></th>').join('')}</tr></thead><tbody></tbody>`;
    t.caption.textContent = caption;
    t.tHead.querySelectorAll('th').forEach((th, i) => (th.textContent = head[i]));
    for (const r of rows) {
      const tr = t.tBodies[0].insertRow();
      r.forEach((c) => (tr.insertCell().textContent = c));
    }
    return t;
  };
  $('#tables').append(
    table('Speed on a 6 GB laptop GPU (qwen3:8b)', ['Measure', 'Before', 'After'], SPEED.map((r) => [r.label, r.before + r.unit, r.after + r.unit])),
    table('Eval cases the fixes turned around (passing runs)', ['Case', 'Before', 'After'], FIXES.map((r) => [r.label, `${r.b[0]}/${r.b[1]}`, `${r.a[0]}/${r.a[1]}`])),
    table('Models on the first 33 agent evals', ['Model', 'Passed'], MODELS.map((m) => [m.label, `${m.v}/33`])),
    table('Tool output by context window', ['Model', 'Characters'], [['Local, 4K', fmt(3500)], ['Local, 8K', fmt(6000)], ['Local, 16K', fmt(12000)], ['Cloud', fmt(8000)]]),
  );

  /* =================================================================
     Search: two rankings, one list
     ================================================================= */

  const WORDS = ['Insurance claims', 'Call list', 'Weekly log, Nov'];
  const MEANING = ['Teeth cleaning Thursday', 'Insurance claims', 'Health checklist'];
  const fill = (ol, items) => ol.replaceChildren(...items.map((t) => { const li = document.createElement('li'); li.textContent = t; return li; }));
  fill($('#f-words'), WORDS);
  fill($('#f-meaning'), MEANING);
  const fused = (() => {
    const s = new Map();
    const add = (list, src) => list.forEach((t, i) => {
      const e = s.get(t) || { t, score: 0, from: [] };
      e.score += 1 / (60 + i + 1);
      e.from.push(`${src} #${i + 1}`);
      s.set(t, e);
    });
    add(WORDS, 'words'); add(MEANING, 'meaning');
    return [...s.values()].sort((a, b) => b.score - a.score);
  })();
  const merged = $('#f-merged');
  async function fuse() {
    merged.replaceChildren();
    const srcs = [...document.querySelectorAll('#f-words li, #f-meaning li')];
    for (let i = 0; i < fused.length; i++) {
      const f = fused[i];
      srcs.forEach((li) => li.classList.toggle('pulse', li.textContent === f.t));
      const li = document.createElement('li');
      if (i === 0) li.className = 'top';
      li.append(f.t);
      const sm = document.createElement('small');
      sm.textContent = `${f.from.join(' + ')} · ${f.score.toFixed(4)}`;
      li.appendChild(sm);
      merged.appendChild(li);
      if (!calm) await wait(700);
    }
    srcs.forEach((li) => li.classList.remove('pulse'));
  }
  const fuseVis = visible($('.fusefig'));
  onView($('.fusefig'), () => {
    fuse();
    if (!calm) setInterval(() => { if (fuseVis.on && !document.hidden) fuse(); }, 9000);
  }, 0.5);
  if (calm) fuse();

  /* =================================================================
     Versions: one note, going back in time
     ================================================================= */

  const VERSIONS = [
    ['Now', 'What you see today', 'Lisbon, three days. Book the tram tour, pack the blue jacket, and find the bakery Ana mentioned.'],
    ['Today 10:40', 'Before Decim changed it', 'lisbon 3 days?? tram tour maybe. jacket. ana said some bakery'],
    ['Yesterday 21:12', 'Before you edited it', 'lisbon in spring. ask ana where to eat'],
    ['Mon 18:05', 'Before you edited it', 'trip ideas'],
  ];
  const verList = $('#ver-list'), verText = $('#ver-text');
  const verBtns = VERSIONS.map(([when, why], i) => {
    const li = document.createElement('li');
    const b = document.createElement('button');
    b.type = 'button';
    b.setAttribute('role', 'radio');
    const w = document.createElement('b'); w.textContent = when;
    const y = document.createElement('span'); y.textContent = why;
    b.append(w, y);
    b.addEventListener('click', () => { verTouched = true; showVersion(i); });
    li.appendChild(b); verList.appendChild(li);
    return b;
  });
  let verTouched = false, verAt = 0;
  function showVersion(i) {
    verAt = i;
    verBtns.forEach((b, j) => b.setAttribute('aria-checked', String(j === i)));
    verText.textContent = VERSIONS[i][2];
    verText.classList.remove('swap'); void verText.offsetWidth; verText.classList.add('swap');
  }
  showVersion(0);
  const verVis = visible($('.verfig'));
  if (!calm) setInterval(() => {
    if (verVis.on && !verTouched && !document.hidden) showVersion((verAt + 1) % VERSIONS.length);
  }, 3200);

  /* =================================================================
     The model lease
     ================================================================= */

  const lz = $('#lease-svg');
  const X0 = 150, X1 = 980, MAX = 100;
  const xm = (m) => X0 + ((X1 - X0) * m) / MAX;
  el('text', { class: 'lbl', x: 0, y: 46 }, lz).textContent = 'thynote';
  el('text', { class: 'lbl', x: 0, y: 106 }, lz).textContent = 'Model in memory';
  el('line', { class: 'axis', x1: X0, x2: X1, y1: 150, y2: 150 }, lz);
  for (let m = 0; m <= MAX; m += 10) {
    el('line', { class: 'tick', x1: xm(m), x2: xm(m), y1: 150, y2: 156 }, lz);
    el('text', { class: 'tick-t', x: xm(m), y: 172 }, lz).textContent = m === 0 ? '0 min' : m;
  }
  const run = el('rect', { class: 'run', x: X0, y: 28, height: 26, rx: 4, width: 0 }, lz);
  const runT = el('text', { class: 'run-t', x: X0 + 10, y: 46 }, lz);
  const lease = el('rect', { class: 'lease', x: X0, y: 88, height: 26, rx: 4, width: 0 }, lz);
  const leaseT = el('text', { class: 'lease-t', x: X0 + 10, y: 106 }, lz);
  const renews = el('g', {}, lz);
  const crashG = el('g', { opacity: 0 }, lz);
  el('line', { class: 'crash', x1: xm(60), x2: xm(60), y1: 20, y2: 124 }, crashG);
  el('text', { class: 'crash-t', x: xm(60) + 8, y: 20 }, crashG).textContent = 'thynote crashes: no more renewals';
  const freeG = el('g', { opacity: 0 }, lz);
  el('text', { class: 'free-t', x: xm(80) + 8, y: 136 }, freeG).textContent = 'Ollama frees it, ≤ 30 min later';
  const head = el('line', { class: 'head', x1: X0, x2: X0, y1: 22, y2: 150 }, lz);

  function leaseAt(t) {
    const alive = Math.min(t, 60);
    run.setAttribute('width', Math.max(0, xm(alive) - X0));
    runT.textContent = alive > 14 ? 'running' : '';
    const last = Math.floor(Math.min(t, 59.999) / 10) * 10; // the last renewal so far
    const end = Math.min(last + 30, t <= 60 ? Infinity : last + 30);
    const shown = Math.min(Math.max(t, 0), end);
    lease.setAttribute('width', Math.max(0, xm(shown) - X0));
    lease.setAttribute('x', X0);
    leaseT.textContent = shown > 30 ? (t < 60 ? `lease ends at ${last + 30} min, renewed every 10` : 'lease runs out') : '';
    renews.replaceChildren();
    for (let m = 0; m <= Math.min(t, 50); m += 10) el('rect', { class: 'renew', x: xm(m) - 4, y: 80, width: 8, height: 8, rx: 1.5, transform: `rotate(45 ${xm(m)} 84)` }, renews);
    crashG.setAttribute('opacity', t >= 60 ? 1 : 0);
    freeG.setAttribute('opacity', t >= 80 ? 1 : 0);
    head.setAttribute('x1', xm(t)); head.setAttribute('x2', xm(t));
    head.setAttribute('opacity', t >= MAX ? 0 : 1);
  }
  leaseAt(MAX); // resting state: the whole story
  const leaseVis = visible($('.leasefig'));
  if (!calm) onView($('.leasefig'), () => {
    let t0 = performance.now(), idle = false;
    const f = (now) => {
      // Off screen: hold the finished picture, and start over on return.
      if (!leaseVis.on || document.hidden) {
        if (!idle) { leaseAt(MAX); idle = true; }
        t0 = now; requestAnimationFrame(f); return;
      }
      idle = false;
      const k = (now - t0) / 11000; // 11 s for 100 minutes, then a pause
      if (k > 1.35) t0 = now;
      leaseAt(Math.min(MAX, Math.max(0, k * MAX)));
      requestAnimationFrame(f);
    };
    requestAnimationFrame(f);
  }, 0.5);
})();
