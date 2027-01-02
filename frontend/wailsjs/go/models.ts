export namespace app {
	
	export class LaunchItem {
	    kind: string;
	    url?: string;
	    name?: string;
	    data?: string;
	
	    static createFrom(source: any = {}) {
	        return new LaunchItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.url = source["url"];
	        this.name = source["name"];
	        this.data = source["data"];
	    }
	}

}

export namespace companion {
	
	export class SharedFile {
	    id: string;
	    name: string;
	    size: number;
	
	    static createFrom(source: any = {}) {
	        return new SharedFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.size = source["size"];
	    }
	}
	export class Status {
	    enabled: boolean;
	    port: number;
	    lanIp: string;
	    url: string;
	    pin: string;
	    pinRequired: boolean;
	    theme: string;
	    accentColor: string;
	    autoShutdown: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.port = source["port"];
	        this.lanIp = source["lanIp"];
	        this.url = source["url"];
	        this.pin = source["pin"];
	        this.pinRequired = source["pinRequired"];
	        this.theme = source["theme"];
	        this.accentColor = source["accentColor"];
	        this.autoShutdown = source["autoShutdown"];
	    }
	}
	export class UploadedFile {
	    name: string;
	    size: number;
	    modTime: number;
	
	    static createFrom(source: any = {}) {
	        return new UploadedFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.size = source["size"];
	        this.modTime = source["modTime"];
	    }
	}

}

export namespace embed {
	
	export class FS {
	
	
	    static createFrom(source: any = {}) {
	        return new FS(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	
	    }
	}

}

export namespace media {
	
	export class MediaDownloadRequest {
	    url: string;
	    formatId: string;
	    kind: string;
	    title?: string;
	    thumbnail?: string;
	    formatLabel?: string;
	    durationText?: string;
	
	    static createFrom(source: any = {}) {
	        return new MediaDownloadRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.url = source["url"];
	        this.formatId = source["formatId"];
	        this.kind = source["kind"];
	        this.title = source["title"];
	        this.thumbnail = source["thumbnail"];
	        this.formatLabel = source["formatLabel"];
	        this.durationText = source["durationText"];
	    }
	}
	export class MediaFormat {
	    formatId: string;
	    ext: string;
	    resolution: string;
	    height: number;
	    kind: string;
	    label: string;
	    filesize: number;
	
	    static createFrom(source: any = {}) {
	        return new MediaFormat(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.formatId = source["formatId"];
	        this.ext = source["ext"];
	        this.resolution = source["resolution"];
	        this.height = source["height"];
	        this.kind = source["kind"];
	        this.label = source["label"];
	        this.filesize = source["filesize"];
	    }
	}
	export class MediaProbeResult {
	    title: string;
	    durationSec: number;
	    thumbnail: string;
	    url: string;
	    formats: MediaFormat[];
	
	    static createFrom(source: any = {}) {
	        return new MediaProbeResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.title = source["title"];
	        this.durationSec = source["durationSec"];
	        this.thumbnail = source["thumbnail"];
	        this.url = source["url"];
	        this.formats = this.convertValues(source["formats"], MediaFormat);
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
	export class ToolStatus {
	    ytdlpInstalled: boolean;
	    ytdlpVersion: string;
	    ytdlpPath: string;
	    toolsDir: string;
	
	    static createFrom(source: any = {}) {
	        return new ToolStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ytdlpInstalled = source["ytdlpInstalled"];
	        this.ytdlpVersion = source["ytdlpVersion"];
	        this.ytdlpPath = source["ytdlpPath"];
	        this.toolsDir = source["toolsDir"];
	    }
	}

}

export namespace options {
	
	export class SecondInstanceData {
	    Args: string[];
	    WorkingDirectory: string;
	
	    static createFrom(source: any = {}) {
	        return new SecondInstanceData(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Args = source["Args"];
	        this.WorkingDirectory = source["WorkingDirectory"];
	    }
	}

}

export namespace system {
	
	export class UpdateComponent {
	    id: string;
	    name: string;
	    assetName: string;
	    assetURL: string;
	    expectedSha256?: string;
	    isInstaller: boolean;
	
	    static createFrom(source: any = {}) {
	        return new UpdateComponent(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.assetName = source["assetName"];
	        this.assetURL = source["assetURL"];
	        this.expectedSha256 = source["expectedSha256"];
	        this.isInstaller = source["isInstaller"];
	    }
	}
	export class UpdateInfo {
	    available: boolean;
	    currentVersion: string;
	    latestVersion: string;
	    releaseNotes: string;
	    assetName: string;
	    assetURL: string;
	    expectedSha256?: string;
	    isInstaller: boolean;
	    releaseURL: string;
	    components?: UpdateComponent[];
	
	    static createFrom(source: any = {}) {
	        return new UpdateInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.available = source["available"];
	        this.currentVersion = source["currentVersion"];
	        this.latestVersion = source["latestVersion"];
	        this.releaseNotes = source["releaseNotes"];
	        this.assetName = source["assetName"];
	        this.assetURL = source["assetURL"];
	        this.expectedSha256 = source["expectedSha256"];
	        this.isInstaller = source["isInstaller"];
	        this.releaseURL = source["releaseURL"];
	        this.components = this.convertValues(source["components"], UpdateComponent);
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

export namespace types {
	
	export class DuplicateConflict {
	    request: Request;
	    existingId: string;
	    existingName: string;
	    existingPath: string;
	    suggestedName: string;
	    reason: string;
	
	    static createFrom(source: any = {}) {
	        return new DuplicateConflict(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.request = this.convertValues(source["request"], Request);
	        this.existingId = source["existingId"];
	        this.existingName = source["existingName"];
	        this.existingPath = source["existingPath"];
	        this.suggestedName = source["suggestedName"];
	        this.reason = source["reason"];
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
	export class Request {
	    url: string;
	    mirrorUrls?: string[];
	    name: string;
	    dir: string;
	    segments: number;
	    headers: string;
	    cookies: string;
	    sequential: boolean;
	    selectedFiles: number[];
	    size: number;
	    torrentName: string;
	    torrentData: string;
	    onDuplicate: string;
	    scheduleMode: string;
	    scheduleAt: number;
	    scheduleStop: number;
	    verifySha256?: boolean;
	    expectedSha256?: string;
	    autoExtract?: boolean;
	    postCommand?: string;
	    force: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Request(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.url = source["url"];
	        this.mirrorUrls = source["mirrorUrls"];
	        this.name = source["name"];
	        this.dir = source["dir"];
	        this.segments = source["segments"];
	        this.headers = source["headers"];
	        this.cookies = source["cookies"];
	        this.sequential = source["sequential"];
	        this.selectedFiles = source["selectedFiles"];
	        this.size = source["size"];
	        this.torrentName = source["torrentName"];
	        this.torrentData = source["torrentData"];
	        this.onDuplicate = source["onDuplicate"];
	        this.scheduleMode = source["scheduleMode"];
	        this.scheduleAt = source["scheduleAt"];
	        this.scheduleStop = source["scheduleStop"];
	        this.verifySha256 = source["verifySha256"];
	        this.expectedSha256 = source["expectedSha256"];
	        this.autoExtract = source["autoExtract"];
	        this.postCommand = source["postCommand"];
	        this.force = source["force"];
	    }
	}
	export class AddResult {
	    added: number;
	    duplicates: Request[];
	    conflicts?: DuplicateConflict[];
	
	    static createFrom(source: any = {}) {
	        return new AddResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.added = source["added"];
	        this.duplicates = this.convertValues(source["duplicates"], Request);
	        this.conflicts = this.convertValues(source["conflicts"], DuplicateConflict);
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
	export class BandwidthDay {
	    date: string;
	    downloaded: number;
	    uploaded: number;
	    boostBytes: number;
	
	    static createFrom(source: any = {}) {
	        return new BandwidthDay(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.date = source["date"];
	        this.downloaded = source["downloaded"];
	        this.uploaded = source["uploaded"];
	        this.boostBytes = source["boostBytes"];
	    }
	}
	export class BandwidthRule {
	    id: string;
	    name: string;
	    enabled: boolean;
	    days?: number[];
	    startTime: string;
	    endTime: string;
	    capBps: number;
	    priority: number;
	
	    static createFrom(source: any = {}) {
	        return new BandwidthRule(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.enabled = source["enabled"];
	        this.days = source["days"];
	        this.startTime = source["startTime"];
	        this.endTime = source["endTime"];
	        this.capBps = source["capBps"];
	        this.priority = source["priority"];
	    }
	}
	export class BandwidthStats {
	    range: string;
	    totalDown: number;
	    totalUp: number;
	    totalBoost: number;
	    monthDown: number;
	    dataCapGB: number;
	    capPct: number;
	    days: BandwidthDay[];
	
	    static createFrom(source: any = {}) {
	        return new BandwidthStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.range = source["range"];
	        this.totalDown = source["totalDown"];
	        this.totalUp = source["totalUp"];
	        this.totalBoost = source["totalBoost"];
	        this.monthDown = source["monthDown"];
	        this.dataCapGB = source["dataCapGB"];
	        this.capPct = source["capPct"];
	        this.days = this.convertValues(source["days"], BandwidthDay);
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
	export class ChecksumResult {
	    actual: string;
	    match?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ChecksumResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.actual = source["actual"];
	        this.match = source["match"];
	    }
	}
	export class Packet {
	    index: number;
	    segment: number;
	    offset: number;
	    size: number;
	    done: number;
	    state: string;
	
	    static createFrom(source: any = {}) {
	        return new Packet(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.segment = source["segment"];
	        this.offset = source["offset"];
	        this.size = source["size"];
	        this.done = source["done"];
	        this.state = source["state"];
	    }
	}
	export class Segment {
	    size: number;
	    done: number;
	
	    static createFrom(source: any = {}) {
	        return new Segment(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.size = source["size"];
	        this.done = source["done"];
	    }
	}
	export class Download {
	    id: string;
	    name: string;
	    url: string;
	    mirrorUrls?: string[];
	    activeMirror?: string;
	    type: string;
	    category: string;
	    size: number;
	    downloaded: number;
	    speed: number;
	    upSpeed: number;
	    uploaded: number;
	    status: string;
	    error: string;
	    savePath: string;
	    infoHash: string;
	    seeds: number;
	    peers: number;
	    sequential: boolean;
	    addedAt: number;
	    scheduleMode: string;
	    scheduleAt: number;
	    scheduleStop: number;
	    verifySha256?: boolean;
	    expectedSha256?: string;
	    autoExtract?: boolean;
	    postCommand?: string;
	    postActionStatus?: string;
	    segments: Segment[];
	    packets: Packet[];
	
	    static createFrom(source: any = {}) {
	        return new Download(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.url = source["url"];
	        this.mirrorUrls = source["mirrorUrls"];
	        this.activeMirror = source["activeMirror"];
	        this.type = source["type"];
	        this.category = source["category"];
	        this.size = source["size"];
	        this.downloaded = source["downloaded"];
	        this.speed = source["speed"];
	        this.upSpeed = source["upSpeed"];
	        this.uploaded = source["uploaded"];
	        this.status = source["status"];
	        this.error = source["error"];
	        this.savePath = source["savePath"];
	        this.infoHash = source["infoHash"];
	        this.seeds = source["seeds"];
	        this.peers = source["peers"];
	        this.sequential = source["sequential"];
	        this.addedAt = source["addedAt"];
	        this.scheduleMode = source["scheduleMode"];
	        this.scheduleAt = source["scheduleAt"];
	        this.scheduleStop = source["scheduleStop"];
	        this.verifySha256 = source["verifySha256"];
	        this.expectedSha256 = source["expectedSha256"];
	        this.autoExtract = source["autoExtract"];
	        this.postCommand = source["postCommand"];
	        this.postActionStatus = source["postActionStatus"];
	        this.segments = this.convertValues(source["segments"], Segment);
	        this.packets = this.convertValues(source["packets"], Packet);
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
	
	export class ExtensionStatus {
	    connected: boolean;
	    port: number;
	
	    static createFrom(source: any = {}) {
	        return new ExtensionStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.connected = source["connected"];
	        this.port = source["port"];
	    }
	}
	export class InspectFile {
	    index: number;
	    path: string;
	    size: number;
	
	    static createFrom(source: any = {}) {
	        return new InspectFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.path = source["path"];
	        this.size = source["size"];
	    }
	}
	export class InspectRequest {
	    url: string;
	    torrentName: string;
	    torrentData: string;
	
	    static createFrom(source: any = {}) {
	        return new InspectRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.url = source["url"];
	        this.torrentName = source["torrentName"];
	        this.torrentData = source["torrentData"];
	    }
	}
	export class InspectResult {
	    name: string;
	    files: InspectFile[];
	
	    static createFrom(source: any = {}) {
	        return new InspectResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.files = this.convertValues(source["files"], InspectFile);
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
	export class MediaHistoryItem {
	    id: string;
	    title: string;
	    url: string;
	    thumbnail: string;
	    formatLabel: string;
	    filePath: string;
	    fileSizeBytes: number;
	    durationText: string;
	    completedAt: number;
	
	    static createFrom(source: any = {}) {
	        return new MediaHistoryItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.url = source["url"];
	        this.thumbnail = source["thumbnail"];
	        this.formatLabel = source["formatLabel"];
	        this.filePath = source["filePath"];
	        this.fileSizeBytes = source["fileSizeBytes"];
	        this.durationText = source["durationText"];
	        this.completedAt = source["completedAt"];
	    }
	}
	
	
	
	export class Settings {
	    theme: string;
	    accentMode: string;
	    accentColor: string;
	    compact: boolean;
	    showSegments: boolean;
	    showSparkline: boolean;
	    saveDir: string;
	    segments: number;
	    duplicate: string;
	    categorize: boolean;
	    downLimit: number;
	    upLimit: number;
	    maxActive: number;
	    scheduleOn: boolean;
	    scheduleStart: string;
	    scheduleStop: string;
	    dayStart: string;
	    dayEnd: string;
	    nightStart: string;
	    nightEnd: string;
	    autoShutdown: boolean;
	    stopSeeding: boolean;
	    seedRatio: number;
	    dht: boolean;
	    pex: boolean;
	    extPort: number;
	    clipboard: boolean;
	    tray: boolean;
	    trayMode: string;
	    launchAtStartup: boolean;
	    boostSpeed: boolean;
	    syncCookies: boolean;
	    confirmBeforeDownload: boolean;
	    autoThrottle: boolean;
	    throttleLimitKBps: number;
	    dataCapGB: number;
	    companionEnabled: boolean;
	    companionPort: number;
	    companionPinRequired: boolean;
	    bandwidthRules?: BandwidthRule[];
	    defaultVerifySha256: boolean;
	    defaultAutoExtract: boolean;
	    defaultPostCommand: string;
	    notificationsEnabled: boolean;
	    notifyOnComplete: boolean;
	    notifyOnFailed: boolean;
	    notifyActionsEnabled: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.theme = source["theme"];
	        this.accentMode = source["accentMode"];
	        this.accentColor = source["accentColor"];
	        this.compact = source["compact"];
	        this.showSegments = source["showSegments"];
	        this.showSparkline = source["showSparkline"];
	        this.saveDir = source["saveDir"];
	        this.segments = source["segments"];
	        this.duplicate = source["duplicate"];
	        this.categorize = source["categorize"];
	        this.downLimit = source["downLimit"];
	        this.upLimit = source["upLimit"];
	        this.maxActive = source["maxActive"];
	        this.scheduleOn = source["scheduleOn"];
	        this.scheduleStart = source["scheduleStart"];
	        this.scheduleStop = source["scheduleStop"];
	        this.dayStart = source["dayStart"];
	        this.dayEnd = source["dayEnd"];
	        this.nightStart = source["nightStart"];
	        this.nightEnd = source["nightEnd"];
	        this.autoShutdown = source["autoShutdown"];
	        this.stopSeeding = source["stopSeeding"];
	        this.seedRatio = source["seedRatio"];
	        this.dht = source["dht"];
	        this.pex = source["pex"];
	        this.extPort = source["extPort"];
	        this.clipboard = source["clipboard"];
	        this.tray = source["tray"];
	        this.trayMode = source["trayMode"];
	        this.launchAtStartup = source["launchAtStartup"];
	        this.boostSpeed = source["boostSpeed"];
	        this.syncCookies = source["syncCookies"];
	        this.confirmBeforeDownload = source["confirmBeforeDownload"];
	        this.autoThrottle = source["autoThrottle"];
	        this.throttleLimitKBps = source["throttleLimitKBps"];
	        this.dataCapGB = source["dataCapGB"];
	        this.companionEnabled = source["companionEnabled"];
	        this.companionPort = source["companionPort"];
	        this.companionPinRequired = source["companionPinRequired"];
	        this.bandwidthRules = this.convertValues(source["bandwidthRules"], BandwidthRule);
	        this.defaultVerifySha256 = source["defaultVerifySha256"];
	        this.defaultAutoExtract = source["defaultAutoExtract"];
	        this.defaultPostCommand = source["defaultPostCommand"];
	        this.notificationsEnabled = source["notificationsEnabled"];
	        this.notifyOnComplete = source["notifyOnComplete"];
	        this.notifyOnFailed = source["notifyOnFailed"];
	        this.notifyActionsEnabled = source["notifyActionsEnabled"];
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
	export class ThrottleState {
	    active: boolean;
	    reason: string;
	    overridden: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ThrottleState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.active = source["active"];
	        this.reason = source["reason"];
	        this.overridden = source["overridden"];
	    }
	}

}

