export namespace agent {
	
	export class Action {
	    id: string;
	    tool: string;
	    summary: string;
	    canUndo: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Action(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.tool = source["tool"];
	        this.summary = source["summary"];
	        this.canUndo = source["canUndo"];
	    }
	}
	export class Ref {
	    noteId: string;
	    title: string;
	    role: string;
	
	    static createFrom(source: any = {}) {
	        return new Ref(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.noteId = source["noteId"];
	        this.title = source["title"];
	        this.role = source["role"];
	    }
	}
	export class Outcome {
	    runId: string;
	    status: string;
	    reply: string;
	    hint?: string;
	    actions: Action[];
	    refs: Ref[];
	    steps: number;
	    usage: llm.Usage;
	
	    static createFrom(source: any = {}) {
	        return new Outcome(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.runId = source["runId"];
	        this.status = source["status"];
	        this.reply = source["reply"];
	        this.hint = source["hint"];
	        this.actions = this.convertValues(source["actions"], Action);
	        this.refs = this.convertValues(source["refs"], Ref);
	        this.steps = source["steps"];
	        this.usage = this.convertValues(source["usage"], llm.Usage);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class RunSummary {
	    id: string;
	    startedAt: number;
	    endedAt?: number;
	    provider: string;
	    model: string;
	    locality: string;
	    prompt: string;
	    status: string;
	    steps: number;
	    tokensIn: number;
	    tokensOut: number;
	
	    static createFrom(source: any = {}) {
	        return new RunSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.startedAt = source["startedAt"];
	        this.endedAt = source["endedAt"];
	        this.provider = source["provider"];
	        this.model = source["model"];
	        this.locality = source["locality"];
	        this.prompt = source["prompt"];
	        this.status = source["status"];
	        this.steps = source["steps"];
	        this.tokensIn = source["tokensIn"];
	        this.tokensOut = source["tokensOut"];
	    }
	}
	export class TraceEvent {
	    seq: number;
	    at: number;
	    kind: string;
	    data: number[];
	
	    static createFrom(source: any = {}) {
	        return new TraceEvent(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.seq = source["seq"];
	        this.at = source["at"];
	        this.kind = source["kind"];
	        this.data = source["data"];
	    }
	}

}

export namespace app {
	
	export class Computer {
	    gpu: string;
	    vram: number;
	    ram: number;
	    cpu: string;
	    cores: number;
	    remote: boolean;
	    context: number;
	    fits: Record<string, localai.Fit>;
	    advice: string;
	
	    static createFrom(source: any = {}) {
	        return new Computer(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.gpu = source["gpu"];
	        this.vram = source["vram"];
	        this.ram = source["ram"];
	        this.cpu = source["cpu"];
	        this.cores = source["cores"];
	        this.remote = source["remote"];
	        this.context = source["context"];
	        this.fits = this.convertValues(source["fits"], localai.Fit, true);
	        this.advice = source["advice"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Created {
	    note: notes.Note;
	    filedBy?: schedule.Context;
	    newFolder: string;
	
	    static createFrom(source: any = {}) {
	        return new Created(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.note = this.convertValues(source["note"], notes.Note);
	        this.filedBy = this.convertValues(source["filedBy"], schedule.Context);
	        this.newFolder = source["newFolder"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DataStatus {
	    restored: boolean;
	    pending: boolean;
	
	    static createFrom(source: any = {}) {
	        return new DataStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.restored = source["restored"];
	        this.pending = source["pending"];
	    }
	}
	export class FastStatus {
	    startedByUs: boolean;
	    saved: boolean;
	    remote: boolean;
	
	    static createFrom(source: any = {}) {
	        return new FastStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.startedByUs = source["startedByUs"];
	        this.saved = source["saved"];
	        this.remote = source["remote"];
	    }
	}
	export class ProviderInfo {
	    id: string;
	    name: string;
	    locality: string;
	    needsKey: boolean;
	    defaultModel: string;
	    embedModel?: string;
	    summary: string;
	    dataFlow: string;
	    retention: string;
	    pros: string[];
	    cons: string[];
	    policyUrl?: string;
	    where?: string;
	    hasKey: boolean;
	    keySaved: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ProviderInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.locality = source["locality"];
	        this.needsKey = source["needsKey"];
	        this.defaultModel = source["defaultModel"];
	        this.embedModel = source["embedModel"];
	        this.summary = source["summary"];
	        this.dataFlow = source["dataFlow"];
	        this.retention = source["retention"];
	        this.pros = source["pros"];
	        this.cons = source["cons"];
	        this.policyUrl = source["policyUrl"];
	        this.where = source["where"];
	        this.hasKey = source["hasKey"];
	        this.keySaved = source["keySaved"];
	    }
	}
	export class ServerCheck {
	    url: string;
	    reachable: boolean;
	    version: string;
	    models: number;
	    where: string;
	    encrypted: boolean;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new ServerCheck(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.url = source["url"];
	        this.reachable = source["reachable"];
	        this.version = source["version"];
	        this.models = source["models"];
	        this.where = source["where"];
	        this.encrypted = source["encrypted"];
	        this.error = source["error"];
	    }
	}
	export class SmartStatus {
	    mode: string;
	    model: string;
	    lastRun: number;
	    lastError: string;
	    checks: number;
	    found: number;
	    tokensIn: number;
	    tokensOut: number;
	
	    static createFrom(source: any = {}) {
	        return new SmartStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mode = source["mode"];
	        this.model = source["model"];
	        this.lastRun = source["lastRun"];
	        this.lastError = source["lastError"];
	        this.checks = source["checks"];
	        this.found = source["found"];
	        this.tokensIn = source["tokensIn"];
	        this.tokensOut = source["tokensOut"];
	    }
	}
	export class Turn {
	    role: string;
	    content: string;
	
	    static createFrom(source: any = {}) {
	        return new Turn(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.role = source["role"];
	        this.content = source["content"];
	    }
	}
	export class View {
	    openNote: string;
	    recent: string[];
	
	    static createFrom(source: any = {}) {
	        return new View(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.openNote = source["openNote"];
	        this.recent = source["recent"];
	    }
	}

}

export namespace llm {
	
	export class Usage {
	    inputTokens: number;
	    outputTokens: number;
	
	    static createFrom(source: any = {}) {
	        return new Usage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.inputTokens = source["inputTokens"];
	        this.outputTokens = source["outputTokens"];
	    }
	}

}

export namespace localai {
	
	export class Fit {
	    level: string;
	    need: number;
	    gpuShare: number;
	    label: string;
	    detail: string;
	
	    static createFrom(source: any = {}) {
	        return new Fit(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.level = source["level"];
	        this.need = source["need"];
	        this.gpuShare = source["gpuShare"];
	        this.label = source["label"];
	        this.detail = source["detail"];
	    }
	}
	export class Loaded {
	    name: string;
	    size: number;
	    sizeVram: number;
	    expiresAt: number;
	
	    static createFrom(source: any = {}) {
	        return new Loaded(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.size = source["size"];
	        this.sizeVram = source["sizeVram"];
	        this.expiresAt = source["expiresAt"];
	    }
	}
	export class Model {
	    name: string;
	    size: number;
	    modifiedAt: string;
	    family: string;
	    parameters: string;
	    quantization: string;
	
	    static createFrom(source: any = {}) {
	        return new Model(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.size = source["size"];
	        this.modifiedAt = source["modifiedAt"];
	        this.family = source["family"];
	        this.parameters = source["parameters"];
	        this.quantization = source["quantization"];
	    }
	}
	export class Speed {
	    tokensPerSec: number;
	    loadSec: number;
	    gpuShare: number;
	    label: string;
	    detail: string;
	
	    static createFrom(source: any = {}) {
	        return new Speed(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tokensPerSec = source["tokensPerSec"];
	        this.loadSec = source["loadSec"];
	        this.gpuShare = source["gpuShare"];
	        this.label = source["label"];
	        this.detail = source["detail"];
	    }
	}
	export class Status {
	    reachable: boolean;
	    version: string;
	    binary: string;
	    startedByUs: boolean;
	    starting: boolean;
	    remote: boolean;
	    host: string;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.reachable = source["reachable"];
	        this.version = source["version"];
	        this.binary = source["binary"];
	        this.startedByUs = source["startedByUs"];
	        this.starting = source["starting"];
	        this.remote = source["remote"];
	        this.host = source["host"];
	    }
	}
	export class Suggestion {
	    name: string;
	    use: string;
	    size: string;
	    tools: boolean;
	    note: string;
	
	    static createFrom(source: any = {}) {
	        return new Suggestion(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.use = source["use"];
	        this.size = source["size"];
	        this.tools = source["tools"];
	        this.note = source["note"];
	    }
	}

}

export namespace media {
	
	export class Saved {
	    src: string;
	    kind: string;
	    name: string;
	    size: number;
	
	    static createFrom(source: any = {}) {
	        return new Saved(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.src = source["src"];
	        this.kind = source["kind"];
	        this.name = source["name"];
	        this.size = source["size"];
	    }
	}

}

export namespace notes {
	
	export class FiledNote {
	    id: string;
	    folder: string;
	
	    static createFrom(source: any = {}) {
	        return new FiledNote(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.folder = source["folder"];
	    }
	}
	export class Folder {
	    name: string;
	    count: number;
	    color: string;
	
	    static createFrom(source: any = {}) {
	        return new Folder(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.count = source["count"];
	        this.color = source["color"];
	    }
	}
	export class DeletedFolder {
	    folders: Folder[];
	    notes: FiledNote[];
	
	    static createFrom(source: any = {}) {
	        return new DeletedFolder(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.folders = this.convertValues(source["folders"], Folder);
	        this.notes = this.convertValues(source["notes"], FiledNote);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class Link {
	    id: string;
	    title: string;
	
	    static createFrom(source: any = {}) {
	        return new Link(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	    }
	}
	export class Note {
	    id: string;
	    title: string;
	    body: string;
	    folder: string;
	    context: string;
	    icon: string;
	    locked: boolean;
	    open: boolean;
	    createdAt: number;
	    updatedAt: number;
	
	    static createFrom(source: any = {}) {
	        return new Note(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.body = source["body"];
	        this.folder = source["folder"];
	        this.context = source["context"];
	        this.icon = source["icon"];
	        this.locked = source["locked"];
	        this.open = source["open"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	    }
	}
	export class Summary {
	    id: string;
	    title: string;
	    folder: string;
	    snippet: string;
	    icon: string;
	    locked: boolean;
	    updatedAt: number;
	
	    static createFrom(source: any = {}) {
	        return new Summary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.folder = source["folder"];
	        this.snippet = source["snippet"];
	        this.icon = source["icon"];
	        this.locked = source["locked"];
	        this.updatedAt = source["updatedAt"];
	    }
	}
	export class Trashed {
	    id: string;
	    title: string;
	    folder: string;
	    deletedAt: number;
	
	    static createFrom(source: any = {}) {
	        return new Trashed(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.folder = source["folder"];
	        this.deletedAt = source["deletedAt"];
	    }
	}
	export class Version {
	    id: string;
	    title: string;
	    chars: number;
	    reason: string;
	    createdAt: number;
	
	    static createFrom(source: any = {}) {
	        return new Version(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.chars = source["chars"];
	        this.reason = source["reason"];
	        this.createdAt = source["createdAt"];
	    }
	}

}

export namespace schedule {
	
	export class Block {
	    id: string;
	    title: string;
	    weekday: number;
	    startMin: number;
	    endMin: number;
	    folder: string;
	    validFrom?: number;
	    validUntil?: number;
	
	    static createFrom(source: any = {}) {
	        return new Block(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.weekday = source["weekday"];
	        this.startMin = source["startMin"];
	        this.endMin = source["endMin"];
	        this.folder = source["folder"];
	        this.validFrom = source["validFrom"];
	        this.validUntil = source["validUntil"];
	    }
	}
	export class CalendarSource {
	    name: string;
	    events: number;
	
	    static createFrom(source: any = {}) {
	        return new CalendarSource(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.events = source["events"];
	    }
	}
	export class Context {
	    title: string;
	    folder: string;
	    source: string;
	    startsAt: number;
	    endsAt: number;
	
	    static createFrom(source: any = {}) {
	        return new Context(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.title = source["title"];
	        this.folder = source["folder"];
	        this.source = source["source"];
	        this.startsAt = source["startsAt"];
	        this.endsAt = source["endsAt"];
	    }
	}
	export class Event {
	    id: string;
	    source: string;
	    title: string;
	    startAt: number;
	    endAt: number;
	    folder: string;
	
	    static createFrom(source: any = {}) {
	        return new Event(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.source = source["source"];
	        this.title = source["title"];
	        this.startAt = source["startAt"];
	        this.endAt = source["endAt"];
	        this.folder = source["folder"];
	    }
	}
	export class ImportResult {
	    source: string;
	    occurrences: number;
	    events: number;
	    skippedAllDay: number;
	
	    static createFrom(source: any = {}) {
	        return new ImportResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.source = source["source"];
	        this.occurrences = source["occurrences"];
	        this.events = source["events"];
	        this.skippedAllDay = source["skippedAllDay"];
	    }
	}

}

export namespace search {
	
	export class FolderGuess {
	    folder: string;
	    score: number;
	
	    static createFrom(source: any = {}) {
	        return new FolderGuess(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.folder = source["folder"];
	        this.score = source["score"];
	    }
	}
	export class Hit {
	    noteId: string;
	    title: string;
	    folder: string;
	    snippet: string;
	    updatedAt: number;
	    score: number;
	    byWords: boolean;
	    byMeaning: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Hit(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.noteId = source["noteId"];
	        this.title = source["title"];
	        this.folder = source["folder"];
	        this.snippet = source["snippet"];
	        this.updatedAt = source["updatedAt"];
	        this.score = source["score"];
	        this.byWords = source["byWords"];
	        this.byMeaning = source["byMeaning"];
	    }
	}
	export class IndexStatus {
	    embedder: string;
	    notes: number;
	    pending: number;
	    lastError: string;
	
	    static createFrom(source: any = {}) {
	        return new IndexStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.embedder = source["embedder"];
	        this.notes = source["notes"];
	        this.pending = source["pending"];
	        this.lastError = source["lastError"];
	    }
	}

}

export namespace settings {
	
	export class Theme {
	    id: string;
	    name: string;
	    bg: string;
	    text: string;
	    accent: string;
	
	    static createFrom(source: any = {}) {
	        return new Theme(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.bg = source["bg"];
	        this.text = source["text"];
	        this.accent = source["accent"];
	    }
	}
	export class Settings {
	    chatProvider: string;
	    chatModel: string;
	    embedProvider: string;
	    embedModel: string;
	    ollamaUrl: string;
	    maxSteps: number;
	    timeoutSec: number;
	    dayFirstDates: boolean;
	    localMetrics: boolean;
	    keepAlive: string;
	    manageOllama: boolean;
	    suggestFolders: boolean;
	    selectionModel: string;
	    smartTasks: string;
	    localModel: string;
	    localThinking: boolean;
	    localContext: number;
	    noteFont: string;
	    uiFont: string;
	    codeFont: string;
	    noteSize: number;
	    spellcheck: boolean;
	    scrollbars: string;
	    formatBar: boolean;
	    zoom: number;
	    vaultMinutes: number;
	    theme: string;
	    themes: Theme[];
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.chatProvider = source["chatProvider"];
	        this.chatModel = source["chatModel"];
	        this.embedProvider = source["embedProvider"];
	        this.embedModel = source["embedModel"];
	        this.ollamaUrl = source["ollamaUrl"];
	        this.maxSteps = source["maxSteps"];
	        this.timeoutSec = source["timeoutSec"];
	        this.dayFirstDates = source["dayFirstDates"];
	        this.localMetrics = source["localMetrics"];
	        this.keepAlive = source["keepAlive"];
	        this.manageOllama = source["manageOllama"];
	        this.suggestFolders = source["suggestFolders"];
	        this.selectionModel = source["selectionModel"];
	        this.smartTasks = source["smartTasks"];
	        this.localModel = source["localModel"];
	        this.localThinking = source["localThinking"];
	        this.localContext = source["localContext"];
	        this.noteFont = source["noteFont"];
	        this.uiFont = source["uiFont"];
	        this.codeFont = source["codeFont"];
	        this.noteSize = source["noteSize"];
	        this.spellcheck = source["spellcheck"];
	        this.scrollbars = source["scrollbars"];
	        this.formatBar = source["formatBar"];
	        this.zoom = source["zoom"];
	        this.vaultMinutes = source["vaultMinutes"];
	        this.theme = source["theme"];
	        this.themes = this.convertValues(source["themes"], Theme);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace syncer {
	
	export class DriveStatus {
	    path: string;
	    present: boolean;
	    lastSync: number;
	
	    static createFrom(source: any = {}) {
	        return new DriveStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.present = source["present"];
	        this.lastSync = source["lastSync"];
	    }
	}
	export class PairInfo {
	    code: string;
	    addresses: string[];
	    expiresAt: number;
	
	    static createFrom(source: any = {}) {
	        return new PairInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.addresses = source["addresses"];
	        this.expiresAt = source["expiresAt"];
	    }
	}
	export class PeerStatus {
	    id: string;
	    name: string;
	    online: boolean;
	    lastSync: number;
	
	    static createFrom(source: any = {}) {
	        return new PeerStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.online = source["online"];
	        this.lastSync = source["lastSync"];
	    }
	}
	export class Status {
	    name: string;
	    syncing: boolean;
	    peers: PeerStatus[];
	    drive?: DriveStatus;
	    pairing?: PairInfo;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.syncing = source["syncing"];
	        this.peers = this.convertValues(source["peers"], PeerStatus);
	        this.drive = this.convertValues(source["drive"], DriveStatus);
	        this.pairing = this.convertValues(source["pairing"], PairInfo);
	        this.error = source["error"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace tasks {
	
	export class Task {
	    id: string;
	    noteId: string;
	    noteTitle: string;
	    text: string;
	    dueAt?: number;
	    hasTime: boolean;
	    done: boolean;
	    source: string;
	
	    static createFrom(source: any = {}) {
	        return new Task(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.noteId = source["noteId"];
	        this.noteTitle = source["noteTitle"];
	        this.text = source["text"];
	        this.dueAt = source["dueAt"];
	        this.hasTime = source["hasTime"];
	        this.done = source["done"];
	        this.source = source["source"];
	    }
	}

}

export namespace telemetry {
	
	export class AgentStats {
	    runs: number;
	    byStatus: Record<string, number>;
	    byProvider: Record<string, number>;
	    cloudRuns: number;
	    tokensIn: number;
	    tokensOut: number;
	    avgSteps: number;
	    approved: number;
	    denied: number;
	    toolsCalled: Record<string, number>;
	
	    static createFrom(source: any = {}) {
	        return new AgentStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.runs = source["runs"];
	        this.byStatus = source["byStatus"];
	        this.byProvider = source["byProvider"];
	        this.cloudRuns = source["cloudRuns"];
	        this.tokensIn = source["tokensIn"];
	        this.tokensOut = source["tokensOut"];
	        this.avgSteps = source["avgSteps"];
	        this.approved = source["approved"];
	        this.denied = source["denied"];
	        this.toolsCalled = source["toolsCalled"];
	    }
	}
	export class DayCount {
	    day: string;
	    count: number;
	
	    static createFrom(source: any = {}) {
	        return new DayCount(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.day = source["day"];
	        this.count = source["count"];
	    }
	}
	export class Latency {
	    count: number;
	    p50: number;
	    p95: number;
	    max: number;
	
	    static createFrom(source: any = {}) {
	        return new Latency(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.count = source["count"];
	        this.p50 = source["p50"];
	        this.p95 = source["p95"];
	        this.max = source["max"];
	    }
	}
	export class NamedCount {
	    name: string;
	    count: number;
	
	    static createFrom(source: any = {}) {
	        return new NamedCount(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.count = source["count"];
	    }
	}
	export class NoteStats {
	    total: number;
	    created: number;
	    edited: number;
	    words: number;
	    autoFiled: number;
	
	    static createFrom(source: any = {}) {
	        return new NoteStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.total = source["total"];
	        this.created = source["created"];
	        this.edited = source["edited"];
	        this.words = source["words"];
	        this.autoFiled = source["autoFiled"];
	    }
	}
	export class PerfStats {
	    save: Latency;
	    search: Latency;
	    index: Latency;
	    agent: Latency;
	
	    static createFrom(source: any = {}) {
	        return new PerfStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.save = this.convertValues(source["save"], Latency);
	        this.search = this.convertValues(source["search"], Latency);
	        this.index = this.convertValues(source["index"], Latency);
	        this.agent = this.convertValues(source["agent"], Latency);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SmartStats {
	    checks: number;
	    cloud: number;
	    tokensIn: number;
	    tokensOut: number;
	    found: number;
	
	    static createFrom(source: any = {}) {
	        return new SmartStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.checks = source["checks"];
	        this.cloud = source["cloud"];
	        this.tokensIn = source["tokensIn"];
	        this.tokensOut = source["tokensOut"];
	        this.found = source["found"];
	    }
	}
	export class SearchStats {
	    queries: number;
	    semanticRate: number;
	
	    static createFrom(source: any = {}) {
	        return new SearchStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.queries = source["queries"];
	        this.semanticRate = source["semanticRate"];
	    }
	}
	export class TaskStats {
	    open: number;
	    done: number;
	    overdue: number;
	
	    static createFrom(source: any = {}) {
	        return new TaskStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.open = source["open"];
	        this.done = source["done"];
	        this.overdue = source["overdue"];
	    }
	}
	export class Report {
	    from: number;
	    to: number;
	    notes: NoteStats;
	    tasks: TaskStats;
	    activity: DayCount[];
	    performance: PerfStats;
	    search: SearchStats;
	    agent: AgentStats;
	    smartTasks: SmartStats;
	    contexts: NamedCount[];
	
	    static createFrom(source: any = {}) {
	        return new Report(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.from = source["from"];
	        this.to = source["to"];
	        this.notes = this.convertValues(source["notes"], NoteStats);
	        this.tasks = this.convertValues(source["tasks"], TaskStats);
	        this.activity = this.convertValues(source["activity"], DayCount);
	        this.performance = this.convertValues(source["performance"], PerfStats);
	        this.search = this.convertValues(source["search"], SearchStats);
	        this.agent = this.convertValues(source["agent"], AgentStats);
	        this.smartTasks = this.convertValues(source["smartTasks"], SmartStats);
	        this.contexts = this.convertValues(source["contexts"], NamedCount);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	

}

export namespace transfer {
	
	export class Exported {
	    dir: string;
	    notes: number;
	    files: number;
	    locked: number;
	
	    static createFrom(source: any = {}) {
	        return new Exported(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.dir = source["dir"];
	        this.notes = source["notes"];
	        this.files = source["files"];
	        this.locked = source["locked"];
	    }
	}
	export class Imported {
	    folder: string;
	    notes: number;
	    files: number;
	    skipped: number;
	
	    static createFrom(source: any = {}) {
	        return new Imported(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.folder = source["folder"];
	        this.notes = source["notes"];
	        this.files = source["files"];
	        this.skipped = source["skipped"];
	    }
	}

}

export namespace vault {
	
	export class Locked {
	    stillPlain: number;
	
	    static createFrom(source: any = {}) {
	        return new Locked(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.stillPlain = source["stillPlain"];
	    }
	}
	export class Status {
	    exists: boolean;
	    open: boolean;
	    locked: number;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.exists = source["exists"];
	        this.open = source["open"];
	        this.locked = source["locked"];
	    }
	}

}

