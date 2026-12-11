export namespace main {
	
	export class Job {
	    id: string;
	    title: string;
	    status: string;
	    progress: number;
	    output: string;
	    error: string;
	    logs: string[];
	    createdAt: string;
	    batchId: string;
	    index: number;
	    total: number;
	
	    static createFrom(source: any = {}) {
	        return new Job(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.status = source["status"];
	        this.progress = source["progress"];
	        this.output = source["output"];
	        this.error = source["error"];
	        this.logs = source["logs"];
	        this.createdAt = source["createdAt"];
	        this.batchId = source["batchId"];
	        this.index = source["index"];
	        this.total = source["total"];
	    }
	}
	export class ToolStatus {
	    name: string;
	    installed: boolean;
	    path: string;
	    version: string;
	    detail: string;
	
	    static createFrom(source: any = {}) {
	        return new ToolStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.installed = source["installed"];
	        this.path = source["path"];
	        this.version = source["version"];
	        this.detail = source["detail"];
	    }
	}
	export class SetupStatus {
	    cs2: ToolStatus;
	    hlae: ToolStatus;
	    ffmpeg: ToolStatus;
	    dataDir: string;
	    toolsDir: string;
	
	    static createFrom(source: any = {}) {
	        return new SetupStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.cs2 = this.convertValues(source["cs2"], ToolStatus);
	        this.hlae = this.convertValues(source["hlae"], ToolStatus);
	        this.ffmpeg = this.convertValues(source["ffmpeg"], ToolStatus);
	        this.dataDir = source["dataDir"];
	        this.toolsDir = source["toolsDir"];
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
	export class Settings {
	    outputDir: string;
	    cs2Path: string;
	    pre: number;
	    post: number;
	    multiGap: number;
	    mergeGap: number;
	    hudPreset: string;
	    killfeed: boolean;
	    xray: boolean;
	    width: number;
	    height: number;
	    fps: number;
	    quality: string;
	    encoder: string;
	    displayMode: string;
	    concat: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.outputDir = source["outputDir"];
	        this.cs2Path = source["cs2Path"];
	        this.pre = source["pre"];
	        this.post = source["post"];
	        this.multiGap = source["multiGap"];
	        this.mergeGap = source["mergeGap"];
	        this.hudPreset = source["hudPreset"];
	        this.killfeed = source["killfeed"];
	        this.xray = source["xray"];
	        this.width = source["width"];
	        this.height = source["height"];
	        this.fps = source["fps"];
	        this.quality = source["quality"];
	        this.encoder = source["encoder"];
	        this.displayMode = source["displayMode"];
	        this.concat = source["concat"];
	    }
	}
	export class Kill {
	    tick: number;
	    attackerSteamId: string;
	    victimSteamId: string;
	    weapon: string;
	    headshot: boolean;
	    round: number;
	
	    static createFrom(source: any = {}) {
	        return new Kill(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tick = source["tick"];
	        this.attackerSteamId = source["attackerSteamId"];
	        this.victimSteamId = source["victimSteamId"];
	        this.weapon = source["weapon"];
	        this.headshot = source["headshot"];
	        this.round = source["round"];
	    }
	}
	export class Round {
	    number: number;
	    startTick: number;
	    endTick: number;
	    winner: string;
	
	    static createFrom(source: any = {}) {
	        return new Round(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.number = source["number"];
	        this.startTick = source["startTick"];
	        this.endTick = source["endTick"];
	        this.winner = source["winner"];
	    }
	}
	export class Player {
	    steamId: string;
	    entityId: number;
	    name: string;
	    team: string;
	    kills: number;
	    deaths: number;
	
	    static createFrom(source: any = {}) {
	        return new Player(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.steamId = source["steamId"];
	        this.entityId = source["entityId"];
	        this.name = source["name"];
	        this.team = source["team"];
	        this.kills = source["kills"];
	        this.deaths = source["deaths"];
	    }
	}
	export class DemoSummary {
	    schemaVersion: number;
	    demoPath: string;
	    map: string;
	    tickRate: number;
	    durationTicks: number;
	    players: Player[];
	    rounds: Round[];
	    kills: Kill[];
	
	    static createFrom(source: any = {}) {
	        return new DemoSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.schemaVersion = source["schemaVersion"];
	        this.demoPath = source["demoPath"];
	        this.map = source["map"];
	        this.tickRate = source["tickRate"];
	        this.durationTicks = source["durationTicks"];
	        this.players = this.convertValues(source["players"], Player);
	        this.rounds = this.convertValues(source["rounds"], Round);
	        this.kills = this.convertValues(source["kills"], Kill);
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
	export class LibraryEntry {
	    id: string;
	    name: string;
	    importedAt: string;
	    summary: DemoSummary;
	
	    static createFrom(source: any = {}) {
	        return new LibraryEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.importedAt = source["importedAt"];
	        this.summary = this.convertValues(source["summary"], DemoSummary);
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
	export class AppState {
	    library: LibraryEntry[];
	    settings: Settings;
	    setup: SetupStatus;
	    jobs: Job[];
	
	    static createFrom(source: any = {}) {
	        return new AppState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.library = this.convertValues(source["library"], LibraryEntry);
	        this.settings = this.convertValues(source["settings"], Settings);
	        this.setup = this.convertValues(source["setup"], SetupStatus);
	        this.jobs = this.convertValues(source["jobs"], Job);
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
	export class BatchRenderRequest {
	    demoId: string;
	    playerSteamId: string;
	    playerName: string;
	    playerEntityId: number;
	    sequences: sequences.Sequence[];
	    concat: boolean;
	
	    static createFrom(source: any = {}) {
	        return new BatchRenderRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.demoId = source["demoId"];
	        this.playerSteamId = source["playerSteamId"];
	        this.playerName = source["playerName"];
	        this.playerEntityId = source["playerEntityId"];
	        this.sequences = this.convertValues(source["sequences"], sequences.Sequence);
	        this.concat = source["concat"];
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
	
	
	
	
	
	export class RenderRequest {
	    demoId: string;
	    playerSteamId: string;
	    playerName: string;
	    playerEntityId: number;
	    sequence: sequences.Sequence;
	
	    static createFrom(source: any = {}) {
	        return new RenderRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.demoId = source["demoId"];
	        this.playerSteamId = source["playerSteamId"];
	        this.playerName = source["playerName"];
	        this.playerEntityId = source["playerEntityId"];
	        this.sequence = this.convertValues(source["sequence"], sequences.Sequence);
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
	
	export class SequenceFilter {
	    rounds: number[];
	    minKillsPerRound: number;
	    minKillsPerClip: number;
	
	    static createFrom(source: any = {}) {
	        return new SequenceFilter(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rounds = source["rounds"];
	        this.minKillsPerRound = source["minKillsPerRound"];
	        this.minKillsPerClip = source["minKillsPerClip"];
	    }
	}
	export class SequenceResult {
	    sequences: sequences.Sequence[];
	    totalSeconds: number;
	    playerName: string;
	    playerSteamId: string;
	
	    static createFrom(source: any = {}) {
	        return new SequenceResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sequences = this.convertValues(source["sequences"], sequences.Sequence);
	        this.totalSeconds = source["totalSeconds"];
	        this.playerName = source["playerName"];
	        this.playerSteamId = source["playerSteamId"];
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

export namespace sequences {
	
	export class Sequence {
	    id: string;
	    type: string;
	    playerSteamId: string;
	    round: number;
	    startTick: number;
	    endTick: number;
	    events: number[];
	    enabled: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Sequence(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.type = source["type"];
	        this.playerSteamId = source["playerSteamId"];
	        this.round = source["round"];
	        this.startTick = source["startTick"];
	        this.endTick = source["endTick"];
	        this.events = source["events"];
	        this.enabled = source["enabled"];
	    }
	}

}

