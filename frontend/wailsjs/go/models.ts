export namespace ai {
	
	export class Answer {
	    run: boolean;
	    command: string;
	    content: string;
	    note: string;
	
	    static createFrom(source: any = {}) {
	        return new Answer(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.run = source["run"];
	        this.command = source["command"];
	        this.content = source["content"];
	        this.note = source["note"];
	    }
	}
	export class ProviderConfig {
	    id: string;
	    name: string;
	    kind: string;
	    baseUrl: string;
	    model: string;
	    program?: string;
	    keyEnc?: string;
	    hasKey: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ProviderConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.kind = source["kind"];
	        this.baseUrl = source["baseUrl"];
	        this.model = source["model"];
	        this.program = source["program"];
	        this.keyEnc = source["keyEnc"];
	        this.hasKey = source["hasKey"];
	    }
	}
	export class Config {
	    providers: ProviderConfig[];
	    default: string;
	    autoReadOnly: boolean;
	    timeoutSec: number;
	    mode: string;
	
	    static createFrom(source: any = {}) {
	        return new Config(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.providers = this.convertValues(source["providers"], ProviderConfig);
	        this.default = source["default"];
	        this.autoReadOnly = source["autoReadOnly"];
	        this.timeoutSec = source["timeoutSec"];
	        this.mode = source["mode"];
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

export namespace forward {
	
	export class Status {
	    rule: string;
	    active: boolean;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rule = source["rule"];
	        this.active = source["active"];
	        this.error = source["error"];
	    }
	}

}

export namespace localfs {
	
	export class Entry {
	    name: string;
	    path: string;
	    size: number;
	    modTime: number;
	    mode: string;
	    isDir: boolean;
	    isLink: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Entry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.size = source["size"];
	        this.modTime = source["modTime"];
	        this.mode = source["mode"];
	        this.isDir = source["isDir"];
	        this.isLink = source["isLink"];
	    }
	}
	export class Listing {
	    path: string;
	    parent: string;
	    entries: Entry[];
	
	    static createFrom(source: any = {}) {
	        return new Listing(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.parent = source["parent"];
	        this.entries = this.convertValues(source["entries"], Entry);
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

export namespace main {
	
	export class AIState {
	    mode: string;
	    busy: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AIState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mode = source["mode"];
	        this.busy = source["busy"];
	    }
	}
	export class ConnInfo {
	    id: string;
	    title: string;
	    sessionId: string;
	    remoteHome: string;
	    localDir: string;
	    sftpError: string;
	    forwards: forward.Status[];
	
	    static createFrom(source: any = {}) {
	        return new ConnInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.sessionId = source["sessionId"];
	        this.remoteHome = source["remoteHome"];
	        this.localDir = source["localDir"];
	        this.sftpError = source["sftpError"];
	        this.forwards = this.convertValues(source["forwards"], forward.Status);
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
	export class ImportResult {
	    file: string;
	    added: number;
	    duplicates: number;
	    skipped: string[];
	    missingKeys: string[];
	
	    static createFrom(source: any = {}) {
	        return new ImportResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.file = source["file"];
	        this.added = source["added"];
	        this.duplicates = source["duplicates"];
	        this.skipped = source["skipped"];
	        this.missingKeys = source["missingKeys"];
	    }
	}
	export class PromptAnswer {
	    ok: boolean;
	    value: string;
	    remember: boolean;
	
	    static createFrom(source: any = {}) {
	        return new PromptAnswer(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.value = source["value"];
	        this.remember = source["remember"];
	    }
	}
	export class SessionForm {
	    id: string;
	    name: string;
	    folder: string;
	    host: string;
	    port: number;
	    user: string;
	    authType: string;
	    keyPath: string;
	    keepAlive: number;
	    forwards: store.Forward[];
	    remoteDir: string;
	    localDir: string;
	    hasPassword: boolean;
	    hasPassphrase: boolean;
	    password: string;
	    passphrase: string;
	    forgetSecrets: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SessionForm(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.folder = source["folder"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.user = source["user"];
	        this.authType = source["authType"];
	        this.keyPath = source["keyPath"];
	        this.keepAlive = source["keepAlive"];
	        this.forwards = this.convertValues(source["forwards"], store.Forward);
	        this.remoteDir = source["remoteDir"];
	        this.localDir = source["localDir"];
	        this.hasPassword = source["hasPassword"];
	        this.hasPassphrase = source["hasPassphrase"];
	        this.password = source["password"];
	        this.passphrase = source["passphrase"];
	        this.forgetSecrets = source["forgetSecrets"];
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

export namespace settings {
	
	export class Palette {
	    foreground: string;
	    background: string;
	    cursor: string;
	    selectionBackground: string;
	    black: string;
	    red: string;
	    green: string;
	    yellow: string;
	    blue: string;
	    magenta: string;
	    cyan: string;
	    white: string;
	    brightBlack: string;
	    brightRed: string;
	    brightGreen: string;
	    brightYellow: string;
	    brightBlue: string;
	    brightMagenta: string;
	    brightCyan: string;
	    brightWhite: string;
	
	    static createFrom(source: any = {}) {
	        return new Palette(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.foreground = source["foreground"];
	        this.background = source["background"];
	        this.cursor = source["cursor"];
	        this.selectionBackground = source["selectionBackground"];
	        this.black = source["black"];
	        this.red = source["red"];
	        this.green = source["green"];
	        this.yellow = source["yellow"];
	        this.blue = source["blue"];
	        this.magenta = source["magenta"];
	        this.cyan = source["cyan"];
	        this.white = source["white"];
	        this.brightBlack = source["brightBlack"];
	        this.brightRed = source["brightRed"];
	        this.brightGreen = source["brightGreen"];
	        this.brightYellow = source["brightYellow"];
	        this.brightBlue = source["brightBlue"];
	        this.brightMagenta = source["brightMagenta"];
	        this.brightCyan = source["brightCyan"];
	        this.brightWhite = source["brightWhite"];
	    }
	}
	export class Settings {
	    fontSize: number;
	    fontFamily: string;
	    theme: string;
	    scrollback: number;
	    cursorBlink: boolean;
	    copyOnSelect: boolean;
	    editor: string;
	    dblClickEdit: boolean;
	    colors: Palette;
	    colorLs: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.fontSize = source["fontSize"];
	        this.fontFamily = source["fontFamily"];
	        this.theme = source["theme"];
	        this.scrollback = source["scrollback"];
	        this.cursorBlink = source["cursorBlink"];
	        this.copyOnSelect = source["copyOnSelect"];
	        this.editor = source["editor"];
	        this.dblClickEdit = source["dblClickEdit"];
	        this.colors = this.convertValues(source["colors"], Palette);
	        this.colorLs = source["colorLs"];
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

export namespace store {
	
	export class Forward {
	    type: string;
	    bindAddr: string;
	    bindPort: number;
	    destHost: string;
	    destPort: number;
	
	    static createFrom(source: any = {}) {
	        return new Forward(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.type = source["type"];
	        this.bindAddr = source["bindAddr"];
	        this.bindPort = source["bindPort"];
	        this.destHost = source["destHost"];
	        this.destPort = source["destPort"];
	    }
	}
	export class Snippet {
	    id: string;
	    name: string;
	    command: string;
	    run: boolean;
	    sessionId: string;
	
	    static createFrom(source: any = {}) {
	        return new Snippet(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.command = source["command"];
	        this.run = source["run"];
	        this.sessionId = source["sessionId"];
	    }
	}

}

export namespace transfer {
	
	export class Job {
	    id: string;
	    direction: string;
	    name: string;
	    src: string;
	    dstDir: string;
	    total: number;
	    done: number;
	    files: number;
	    filesDone: number;
	    skipped: number;
	    current: string;
	    state: string;
	    error: string;
	    speed: number;
	
	    static createFrom(source: any = {}) {
	        return new Job(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.direction = source["direction"];
	        this.name = source["name"];
	        this.src = source["src"];
	        this.dstDir = source["dstDir"];
	        this.total = source["total"];
	        this.done = source["done"];
	        this.files = source["files"];
	        this.filesDone = source["filesDone"];
	        this.skipped = source["skipped"];
	        this.current = source["current"];
	        this.state = source["state"];
	        this.error = source["error"];
	        this.speed = source["speed"];
	    }
	}

}

