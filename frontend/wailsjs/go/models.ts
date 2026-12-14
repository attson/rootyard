export namespace docker {

	export class ComposeService {
	    name: string;
	    state: string;
	    image: string;
	    ports: string[];

	    static createFrom(source: any = {}) {
	        return new ComposeService(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.state = source["state"];
	        this.image = source["image"];
	        this.ports = source["ports"];
	    }
	}
	export class ContainerState {
	    id: string;
	    name: string;
	    image: string;
	    state: string;
	    status: string;
	    compose: string;
	    service: string;
	    composeWorkingDir: string;
	    ports: string[];

	    static createFrom(source: any = {}) {
	        return new ContainerState(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.image = source["image"];
	        this.state = source["state"];
	        this.status = source["status"];
	        this.compose = source["compose"];
	        this.service = source["service"];
	        this.composeWorkingDir = source["composeWorkingDir"];
	        this.ports = source["ports"];
	    }
	}
	export class FileData {
	    data: number[];
	    version: string;
	    size: number;
	    modTime: number;
	    isBinary: boolean;
	    mode: number;

	    static createFrom(source: any = {}) {
	        return new FileData(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.data = source["data"];
	        this.version = source["version"];
	        this.size = source["size"];
	        this.modTime = source["modTime"];
	        this.isBinary = source["isBinary"];
	        this.mode = source["mode"];
	    }
	}
	export class FileEntry {
	    name: string;
	    path: string;
	    isDir: boolean;
	    isSymlink: boolean;
	    isSpecial: boolean;
	    size: number;
	    modTime: number;

	    static createFrom(source: any = {}) {
	        return new FileEntry(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.isDir = source["isDir"];
	        this.isSymlink = source["isSymlink"];
	        this.isSpecial = source["isSpecial"];
	        this.size = source["size"];
	        this.modTime = source["modTime"];
	    }
	}
	export class FileSearchResults {
	    matches: FileEntry[];
	    truncated: boolean;

	    static createFrom(source: any = {}) {
	        return new FileSearchResults(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.matches = this.convertValues(source["matches"], FileEntry);
	        this.truncated = source["truncated"];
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
	export class Info {
	    available: boolean;
	    version: string;
	    reason: string;

	    static createFrom(source: any = {}) {
	        return new Info(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.available = source["available"];
	        this.version = source["version"];
	        this.reason = source["reason"];
	    }
	}

}

export namespace filetree {

	export class Entry {
	    name: string;
	    isDir: boolean;
	    size: number;

	    static createFrom(source: any = {}) {
	        return new Entry(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.isDir = source["isDir"];
	        this.size = source["size"];
	    }
	}
	export class FileBytes {
	    data: number[];
	    modTime: number;
	    isBinary: boolean;
	    truncatedAt?: number;

	    static createFrom(source: any = {}) {
	        return new FileBytes(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.data = source["data"];
	        this.modTime = source["modTime"];
	        this.isBinary = source["isBinary"];
	        this.truncatedAt = source["truncatedAt"];
	    }
	}
	export class FileContent {
	    content: string;
	    size: number;
	    truncated: boolean;
	    binary: boolean;

	    static createFrom(source: any = {}) {
	        return new FileContent(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.content = source["content"];
	        this.size = source["size"];
	        this.truncated = source["truncated"];
	        this.binary = source["binary"];
	    }
	}
	export class FileMetaInfo {
	    size: number;
	    modTime: number;
	    isDir: boolean;
	    isBinary: boolean;

	    static createFrom(source: any = {}) {
	        return new FileMetaInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.size = source["size"];
	        this.modTime = source["modTime"];
	        this.isDir = source["isDir"];
	        this.isBinary = source["isBinary"];
	    }
	}
	export class SearchMatch {
	    path: string;
	    name: string;
	    isDir: boolean;

	    static createFrom(source: any = {}) {
	        return new SearchMatch(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.isDir = source["isDir"];
	    }
	}
	export class SearchResults {
	    matches: SearchMatch[];
	    truncated: boolean;

	    static createFrom(source: any = {}) {
	        return new SearchResults(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.matches = this.convertValues(source["matches"], SearchMatch);
	        this.truncated = source["truncated"];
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

export namespace git {

	export class Branches {
	    repo: boolean;
	    branch: string;
	    detached: boolean;
	    dirty: boolean;
	    head: string;
	    local: string[];
	    remote: string[];

	    static createFrom(source: any = {}) {
	        return new Branches(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.repo = source["repo"];
	        this.branch = source["branch"];
	        this.detached = source["detached"];
	        this.dirty = source["dirty"];
	        this.head = source["head"];
	        this.local = source["local"];
	        this.remote = source["remote"];
	    }
	}

}

export namespace main {

	export class AppSettings {
	    language: string;
	    shell: string;
	    autoShell: string;
	    availableShells: string[];
	    logFontFamily: string;
	    logFontSize: number;
	    logLetterSpacing: number;

	    static createFrom(source: any = {}) {
	        return new AppSettings(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.language = source["language"];
	        this.shell = source["shell"];
	        this.autoShell = source["autoShell"];
	        this.availableShells = source["availableShells"];
	        this.logFontFamily = source["logFontFamily"];
	        this.logFontSize = source["logFontSize"];
	        this.logLetterSpacing = source["logLetterSpacing"];
	    }
	}
	export class CommandInput {
	    id: string;
	    name: string;
	    line: string;
	    cwd: string;
	    env: Record<string, string>;
	    isDefault: boolean;

	    static createFrom(source: any = {}) {
	        return new CommandInput(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.line = source["line"];
	        this.cwd = source["cwd"];
	        this.env = source["env"];
	        this.isDefault = source["isDefault"];
	    }
	}
	export class ContainerFileTransfer {
	    cancelled: boolean;
	    path: string;

	    static createFrom(source: any = {}) {
	        return new ContainerFileTransfer(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.cancelled = source["cancelled"];
	        this.path = source["path"];
	    }
	}
	export class EnvironmentPoolScanRoot {
	    path: string;
	    selected: boolean;
	    workspace: boolean;
	    available: boolean;

	    static createFrom(source: any = {}) {
	        return new EnvironmentPoolScanRoot(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.selected = source["selected"];
	        this.workspace = source["workspace"];
	        this.available = source["available"];
	    }
	}
	export class EnvironmentSkillArtifactRequest {
	    skillId: string;

	    static createFrom(source: any = {}) {
	        return new EnvironmentSkillArtifactRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.skillId = source["skillId"];
	    }
	}
	export class EnvironmentSkillFileRequest {
	    skillId: string;
	    path: string;

	    static createFrom(source: any = {}) {
	        return new EnvironmentSkillFileRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.skillId = source["skillId"];
	        this.path = source["path"];
	    }
	}
	export class EnvironmentTargetHistoryRequest {
	    targetId: string;

	    static createFrom(source: any = {}) {
	        return new EnvironmentTargetHistoryRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.targetId = source["targetId"];
	    }
	}
	export class LaunchResult {
	    projectId: string;
	    commandId: string;
	    runId: string;
	    error: string;

	    static createFrom(source: any = {}) {
	        return new LaunchResult(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.projectId = source["projectId"];
	        this.commandId = source["commandId"];
	        this.runId = source["runId"];
	        this.error = source["error"];
	    }
	}
	export class PackageScript {
	    name: string;
	    script: string;

	    static createFrom(source: any = {}) {
	        return new PackageScript(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.script = source["script"];
	    }
	}
	export class UpdateState {
	    current: string;
	    latest: string;
	    available: boolean;
	    notes: string;
	    checking: boolean;
	    lastCheckAt: number;
	    downloading: boolean;
	    downloadPct: number;
	    ready: boolean;
	    error: string;
	    assetUrl: string;
	    assetSize: number;
	    canInstall: boolean;

	    static createFrom(source: any = {}) {
	        return new UpdateState(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.current = source["current"];
	        this.latest = source["latest"];
	        this.available = source["available"];
	        this.notes = source["notes"];
	        this.checking = source["checking"];
	        this.lastCheckAt = source["lastCheckAt"];
	        this.downloading = source["downloading"];
	        this.downloadPct = source["downloadPct"];
	        this.ready = source["ready"];
	        this.error = source["error"];
	        this.assetUrl = source["assetUrl"];
	        this.assetSize = source["assetSize"];
	        this.canInstall = source["canInstall"];
	    }
	}

}

export namespace projectenv {

	export class AcceptTargetCandidateRequest {
	    revision: string;
	    candidateId: string;
	    name?: string;
	    skillPaths: string[];

	    static createFrom(source: any = {}) {
	        return new AcceptTargetCandidateRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.revision = source["revision"];
	        this.candidateId = source["candidateId"];
	        this.name = source["name"];
	        this.skillPaths = source["skillPaths"];
	    }
	}
	export class Issue {
	    code: string;
	    message: string;
	    detail?: string;
	    path?: string;
	    key?: string;
	    blocking?: boolean;

	    static createFrom(source: any = {}) {
	        return new Issue(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.message = source["message"];
	        this.detail = source["detail"];
	        this.path = source["path"];
	        this.key = source["key"];
	        this.blocking = source["blocking"];
	    }
	}
	export class AdapterState {
	    targetId?: string;
	    fingerprint?: string;
	    status?: string;
	    lastApplyAt?: string;
	    lastApplyResult?: string;
	    blockers?: Issue[];

	    static createFrom(source: any = {}) {
	        return new AdapterState(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.targetId = source["targetId"];
	        this.fingerprint = source["fingerprint"];
	        this.status = source["status"];
	        this.lastApplyAt = source["lastApplyAt"];
	        this.lastApplyResult = source["lastApplyResult"];
	        this.blockers = this.convertValues(source["blockers"], Issue);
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
	export class AddTargetRequest {
	    revision: string;
	    path: string;
	    name: string;

	    static createFrom(source: any = {}) {
	        return new AddTargetRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.revision = source["revision"];
	        this.path = source["path"];
	        this.name = source["name"];
	    }
	}
	export class FieldIntent {
	    mode: string;
	    value?: string;
	    poolItemId?: string;

	    static createFrom(source: any = {}) {
	        return new FieldIntent(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mode = source["mode"];
	        this.value = source["value"];
	        this.poolItemId = source["poolItemId"];
	    }
	}
	export class OriginValue {
	    value: string;
	    origin: string;
	    mainConfig: boolean;

	    static createFrom(source: any = {}) {
	        return new OriginValue(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.value = source["value"];
	        this.origin = source["origin"];
	        this.mainConfig = source["mainConfig"];
	    }
	}
	export class Change {
	    key: string;
	    operation: string;
	    current: OriginValue[];
	    desired: FieldIntent;
	    source: Source;
	    issues?: Issue[];

	    static createFrom(source: any = {}) {
	        return new Change(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.operation = source["operation"];
	        this.current = this.convertValues(source["current"], OriginValue);
	        this.desired = this.convertValues(source["desired"], FieldIntent);
	        this.source = this.convertValues(source["source"], Source);
	        this.issues = this.convertValues(source["issues"], Issue);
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
	export class Target {
	    adapter: string;
	    id: string;
	    worktreePath: string;
	    commonDir: string;
	    configPath: string;

	    static createFrom(source: any = {}) {
	        return new Target(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.adapter = source["adapter"];
	        this.id = source["id"];
	        this.worktreePath = source["worktreePath"];
	        this.commonDir = source["commonDir"];
	        this.configPath = source["configPath"];
	    }
	}
	export class ApplyResult {
	    publicationStarted: boolean;
	    nativeFingerprint?: string;
	    target: Target;
	    status: string;
	    fingerprint?: string;
	    changes?: Change[];
	    issues?: Issue[];

	    static createFrom(source: any = {}) {
	        return new ApplyResult(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.publicationStarted = source["publicationStarted"];
	        this.nativeFingerprint = source["nativeFingerprint"];
	        this.target = this.convertValues(source["target"], Target);
	        this.status = source["status"];
	        this.fingerprint = source["fingerprint"];
	        this.changes = this.convertValues(source["changes"], Change);
	        this.issues = this.convertValues(source["issues"], Issue);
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
	export class TargetApplyResult {
	    applyId: string;
	    targetId: string;
	    status: string;
	    providerResults: ApplyResult[];
	    issues: Issue[];
	    rolledBack: boolean;
	    createdAt: string;
	    planId: string;
	    rollbackOf: string;
	    archive: string;

	    static createFrom(source: any = {}) {
	        return new TargetApplyResult(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.applyId = source["applyId"];
	        this.targetId = source["targetId"];
	        this.status = source["status"];
	        this.providerResults = this.convertValues(source["providerResults"], ApplyResult);
	        this.issues = this.convertValues(source["issues"], Issue);
	        this.rolledBack = source["rolledBack"];
	        this.createdAt = source["createdAt"];
	        this.planId = source["planId"];
	        this.rollbackOf = source["rollbackOf"];
	        this.archive = source["archive"];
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
	export class ApplicationBatchTarget {
	    planId: string;
	    targetId: string;
	    path: string;
	    presetId: string;
	    presetName: string;
	    applyId: string;
	    result?: TargetApplyResult;

	    static createFrom(source: any = {}) {
	        return new ApplicationBatchTarget(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.planId = source["planId"];
	        this.targetId = source["targetId"];
	        this.path = source["path"];
	        this.presetId = source["presetId"];
	        this.presetName = source["presetName"];
	        this.applyId = source["applyId"];
	        this.result = this.convertValues(source["result"], TargetApplyResult);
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
	export class Source {
	    kind: string;
	    id?: string;
	    name?: string;

	    static createFrom(source: any = {}) {
	        return new Source(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.id = source["id"];
	        this.name = source["name"];
	    }
	}
	export class ApplicationBatch {
	    id: string;
	    createdAt: string;
	    source: Source;
	    targets: ApplicationBatchTarget[];

	    static createFrom(source: any = {}) {
	        return new ApplicationBatch(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.createdAt = source["createdAt"];
	        this.source = this.convertValues(source["source"], Source);
	        this.targets = this.convertValues(source["targets"], ApplicationBatchTarget);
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


	export class AvailableSkillTokenEstimate {
	    skillId: string;
	    name: string;
	    contentHash: string;
	    entryTokens: number;
	    bodyTokens: number;
	    additionalTokens: number;
	    textFiles: number;
	    skippedFiles: number;
	    complete: boolean;
	    error?: string;
	    path: string;
	    scope: string;
	    description: string;

	    static createFrom(source: any = {}) {
	        return new AvailableSkillTokenEstimate(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.skillId = source["skillId"];
	        this.name = source["name"];
	        this.contentHash = source["contentHash"];
	        this.entryTokens = source["entryTokens"];
	        this.bodyTokens = source["bodyTokens"];
	        this.additionalTokens = source["additionalTokens"];
	        this.textFiles = source["textFiles"];
	        this.skippedFiles = source["skippedFiles"];
	        this.complete = source["complete"];
	        this.error = source["error"];
	        this.path = source["path"];
	        this.scope = source["scope"];
	        this.description = source["description"];
	    }
	}

	export class TextEdit {
	    start: number;
	    end: number;
	    replacement: string;

	    static createFrom(source: any = {}) {
	        return new TextEdit(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.start = source["start"];
	        this.end = source["end"];
	        this.replacement = source["replacement"];
	    }
	}
	export class Snapshot {
	    target: Target;
	    values: Record<string, Array<OriginValue>>;
	    fingerprint: string;
	    issues: Issue[];
	    exists: boolean;

	    static createFrom(source: any = {}) {
	        return new Snapshot(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.target = this.convertValues(source["target"], Target);
	        this.values = this.convertValues(source["values"], Array<OriginValue>, true);
	        this.fingerprint = source["fingerprint"];
	        this.issues = this.convertValues(source["issues"], Issue);
	        this.exists = source["exists"];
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
	export class RepositoryAlias {
	    path: string;
	    ruleIds?: string[];

	    static createFrom(source: any = {}) {
	        return new RepositoryAlias(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.ruleIds = source["ruleIds"];
	    }
	}
	export class ChangePlan {
	    adapter: string;
	    target: Target;
	    repoPath: string;
	    aliases?: RepositoryAlias[];
	    matchingRuleIds?: string[];
	    snapshot: Snapshot;
	    fingerprint: string;
	    desired: Record<string, FieldIntent>;
	    changes: Change[];
	    warnings?: Issue[];
	    blockers?: Issue[];
	    nativeEdits?: TextEdit[];
	    nativeDiff?: string[];

	    static createFrom(source: any = {}) {
	        return new ChangePlan(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.adapter = source["adapter"];
	        this.target = this.convertValues(source["target"], Target);
	        this.repoPath = source["repoPath"];
	        this.aliases = this.convertValues(source["aliases"], RepositoryAlias);
	        this.matchingRuleIds = source["matchingRuleIds"];
	        this.snapshot = this.convertValues(source["snapshot"], Snapshot);
	        this.fingerprint = source["fingerprint"];
	        this.desired = this.convertValues(source["desired"], FieldIntent, true);
	        this.changes = this.convertValues(source["changes"], Change);
	        this.warnings = this.convertValues(source["warnings"], Issue);
	        this.blockers = this.convertValues(source["blockers"], Issue);
	        this.nativeEdits = this.convertValues(source["nativeEdits"], TextEdit);
	        this.nativeDiff = source["nativeDiff"];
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
	export class ClientTokenEstimate {
	    tool: string;
	    configTokens: number;

	    static createFrom(source: any = {}) {
	        return new ClientTokenEstimate(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tool = source["tool"];
	        this.configTokens = source["configTokens"];
	    }
	}
	export class ClonePresetRequest {
	    revision: string;
	    id: string;
	    name: string;

	    static createFrom(source: any = {}) {
	        return new ClonePresetRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.revision = source["revision"];
	        this.id = source["id"];
	        this.name = source["name"];
	    }
	}
	export class ResourceSelection {
	    mode: string;
	    resourceIds: string[];

	    static createFrom(source: any = {}) {
	        return new ResourceSelection(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mode = source["mode"];
	        this.resourceIds = source["resourceIds"];
	    }
	}
	export class ManagedTarget {
	    pendingSkillImport?: boolean;
	    tools?: Record<string, ToolConfiguration>;
	    skillSource?: ResourceSelection;
	    mcpSources?: Record<string, ResourceSelection>;
	    id: string;
	    kind: string;
	    path: string;
	    name?: string;
	    presetId?: string;
	    git?: Record<string, FieldIntent>;
	    codex?: Record<string, FieldIntent>;
	    createdAt: string;

	    static createFrom(source: any = {}) {
	        return new ManagedTarget(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.pendingSkillImport = source["pendingSkillImport"];
	        this.tools = this.convertValues(source["tools"], ToolConfiguration, true);
	        this.skillSource = this.convertValues(source["skillSource"], ResourceSelection);
	        this.mcpSources = this.convertValues(source["mcpSources"], ResourceSelection, true);
	        this.id = source["id"];
	        this.kind = source["kind"];
	        this.path = source["path"];
	        this.name = source["name"];
	        this.presetId = source["presetId"];
	        this.git = this.convertValues(source["git"], FieldIntent, true);
	        this.codex = this.convertValues(source["codex"], FieldIntent, true);
	        this.createdAt = source["createdAt"];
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
	export class Rule {
	    tools?: Record<string, ToolConfiguration>;
	    id: string;
	    name: string;
	    path: string;
	    recursive: boolean;
	    autoDiscover: boolean;
	    presetId?: string;
	    git?: Record<string, FieldIntent>;
	    codex?: Record<string, FieldIntent>;

	    static createFrom(source: any = {}) {
	        return new Rule(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tools = this.convertValues(source["tools"], ToolConfiguration, true);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.path = source["path"];
	        this.recursive = source["recursive"];
	        this.autoDiscover = source["autoDiscover"];
	        this.presetId = source["presetId"];
	        this.git = this.convertValues(source["git"], FieldIntent, true);
	        this.codex = this.convertValues(source["codex"], FieldIntent, true);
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
	export class Preset {
	    launchEnv: Record<string, string>;
	    tools?: Record<string, ToolConfiguration>;
	    id: string;
	    name: string;
	    description?: string;
	    git?: Record<string, FieldIntent>;
	    codex?: Record<string, FieldIntent>;
	    skillIds: string[];

	    static createFrom(source: any = {}) {
	        return new Preset(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.launchEnv = source["launchEnv"];
	        this.tools = this.convertValues(source["tools"], ToolConfiguration, true);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.git = this.convertValues(source["git"], FieldIntent, true);
	        this.codex = this.convertValues(source["codex"], FieldIntent, true);
	        this.skillIds = source["skillIds"];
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
	export class ToolConfiguration {
	    poolItemIds?: Record<string, string>;
	    settings: Record<string, Array<number>>;
	    mcpServerIds: string[];

	    static createFrom(source: any = {}) {
	        return new ToolConfiguration(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.poolItemIds = source["poolItemIds"];
	        this.settings = source["settings"];
	        this.mcpServerIds = source["mcpServerIds"];
	    }
	}
	export class LayerConfig {
	    tools?: Record<string, ToolConfiguration>;
	    presetId?: string;
	    git?: Record<string, FieldIntent>;
	    codex?: Record<string, FieldIntent>;

	    static createFrom(source: any = {}) {
	        return new LayerConfig(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tools = this.convertValues(source["tools"], ToolConfiguration, true);
	        this.presetId = source["presetId"];
	        this.git = this.convertValues(source["git"], FieldIntent, true);
	        this.codex = this.convertValues(source["codex"], FieldIntent, true);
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
	export class SkillPackageMember {
	    name: string;
	    skillId?: string;

	    static createFrom(source: any = {}) {
	        return new SkillPackageMember(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.skillId = source["skillId"];
	    }
	}
	export class SkillPackage {
	    id: string;
	    name: string;
	    source: string;
	    version?: string;
	    members: SkillPackageMember[];

	    static createFrom(source: any = {}) {
	        return new SkillPackage(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.source = source["source"];
	        this.version = source["version"];
	        this.members = this.convertValues(source["members"], SkillPackageMember);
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
	export class SkillResource {
	    id: string;
	    name: string;
	    description?: string;
	    contentHash: string;
	    artifact: string;
	    files: string[];
	    createdAt: string;

	    static createFrom(source: any = {}) {
	        return new SkillResource(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.contentHash = source["contentHash"];
	        this.artifact = source["artifact"];
	        this.files = source["files"];
	        this.createdAt = source["createdAt"];
	    }
	}
	export class IgnoredPoolItem {
	    adapter: string;
	    field: string;
	    value: string;
	    source?: ResourceSource;
	    ignoredAt: string;

	    static createFrom(source: any = {}) {
	        return new IgnoredPoolItem(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.adapter = source["adapter"];
	        this.field = source["field"];
	        this.value = source["value"];
	        this.source = this.convertValues(source["source"], ResourceSource);
	        this.ignoredAt = source["ignoredAt"];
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
	export class ResourceSource {
	    kind: string;
	    id: string;
	    label: string;

	    static createFrom(source: any = {}) {
	        return new ResourceSource(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.id = source["id"];
	        this.label = source["label"];
	    }
	}
	export class PoolItem {
	    id: string;
	    adapter: string;
	    field: string;
	    value: string;
	    source?: ResourceSource;
	    name?: string;
	    description?: string;
	    createdAt: string;
	    updatedAt: string;

	    static createFrom(source: any = {}) {
	        return new PoolItem(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.adapter = source["adapter"];
	        this.field = source["field"];
	        this.value = source["value"];
	        this.source = this.convertValues(source["source"], ResourceSource);
	        this.name = source["name"];
	        this.description = source["description"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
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
	export class MCPServer {
	    id: string;
	    name: string;
	    transport: string;
	    command?: string;
	    args?: string[];
	    env?: Record<string, string>;
	    url?: string;
	    headers?: Record<string, string>;
	    description?: string;

	    static createFrom(source: any = {}) {
	        return new MCPServer(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.transport = source["transport"];
	        this.command = source["command"];
	        this.args = source["args"];
	        this.env = source["env"];
	        this.url = source["url"];
	        this.headers = source["headers"];
	        this.description = source["description"];
	    }
	}
	export class Resources {
	    mcpServers?: MCPServer[];
	    settings: PoolItem[];
	    ignoredSettings: IgnoredPoolItem[];
	    skills: SkillResource[];
	    skillPackages: SkillPackage[];

	    static createFrom(source: any = {}) {
	        return new Resources(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mcpServers = this.convertValues(source["mcpServers"], MCPServer);
	        this.settings = this.convertValues(source["settings"], PoolItem);
	        this.ignoredSettings = this.convertValues(source["ignoredSettings"], IgnoredPoolItem);
	        this.skills = this.convertValues(source["skills"], SkillResource);
	        this.skillPackages = this.convertValues(source["skillPackages"], SkillPackage);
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
	export class LaunchEnvPreset {
	    id: string;
	    name: string;
	    env: Record<string, string>;

	    static createFrom(source: any = {}) {
	        return new LaunchEnvPreset(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.env = source["env"];
	    }
	}
	export class SettingField {
	    adapter: string;
	    key: string;
	    type: string;
	    enabled: boolean;
	    sensitive: boolean;
	    custom: boolean;

	    static createFrom(source: any = {}) {
	        return new SettingField(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.adapter = source["adapter"];
	        this.key = source["key"];
	        this.type = source["type"];
	        this.enabled = source["enabled"];
	        this.sensitive = source["sensitive"];
	        this.custom = source["custom"];
	    }
	}
	export class Config {
	    settingFields?: SettingField[];
	    launchEnvPresets?: LaunchEnvPreset[];
	    skillDiscoveryPaths?: string[];
	    version: number;
	    resources: Resources;
	    defaults: LayerConfig;
	    presets: Preset[];
	    rules: Rule[];
	    targets: ManagedTarget[];

	    static createFrom(source: any = {}) {
	        return new Config(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.settingFields = this.convertValues(source["settingFields"], SettingField);
	        this.launchEnvPresets = this.convertValues(source["launchEnvPresets"], LaunchEnvPreset);
	        this.skillDiscoveryPaths = source["skillDiscoveryPaths"];
	        this.version = source["version"];
	        this.resources = this.convertValues(source["resources"], Resources);
	        this.defaults = this.convertValues(source["defaults"], LayerConfig);
	        this.presets = this.convertValues(source["presets"], Preset);
	        this.rules = this.convertValues(source["rules"], Rule);
	        this.targets = this.convertValues(source["targets"], ManagedTarget);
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
	export class DeleteLaunchEnvPresetRequest {
	    revision: string;
	    id: string;

	    static createFrom(source: any = {}) {
	        return new DeleteLaunchEnvPresetRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.revision = source["revision"];
	        this.id = source["id"];
	    }
	}
	export class DeletePoolItemRequest {
	    revision: string;
	    id: string;

	    static createFrom(source: any = {}) {
	        return new DeletePoolItemRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.revision = source["revision"];
	        this.id = source["id"];
	    }
	}
	export class DeletePresetRequest {
	    revision: string;
	    id: string;

	    static createFrom(source: any = {}) {
	        return new DeletePresetRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.revision = source["revision"];
	        this.id = source["id"];
	    }
	}
	export class DeleteRuleRequest {
	    revision: string;
	    id: string;

	    static createFrom(source: any = {}) {
	        return new DeleteRuleRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.revision = source["revision"];
	        this.id = source["id"];
	    }
	}
	export class DeleteTargetRequest {
	    revision: string;
	    id: string;

	    static createFrom(source: any = {}) {
	        return new DeleteTargetRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.revision = source["revision"];
	        this.id = source["id"];
	    }
	}
	export class EnvironmentFields {
	    git?: Record<string, FieldIntent>;
	    codex?: Record<string, FieldIntent>;

	    static createFrom(source: any = {}) {
	        return new EnvironmentFields(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.git = this.convertValues(source["git"], FieldIntent, true);
	        this.codex = this.convertValues(source["codex"], FieldIntent, true);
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
	export class DoctorRequest {
	    repositoryPaths?: string[];
	    ruleIds?: string[];
	    session?: EnvironmentFields;

	    static createFrom(source: any = {}) {
	        return new DoctorRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.repositoryPaths = source["repositoryPaths"];
	        this.ruleIds = source["ruleIds"];
	        this.session = this.convertValues(source["session"], EnvironmentFields);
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
	export class Document {
	    config: Config;
	    revision: string;

	    static createFrom(source: any = {}) {
	        return new Document(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.config = this.convertValues(source["config"], Config);
	        this.revision = source["revision"];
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


	export class GlobalRedistributionApplyRequest {
	    authorizationId: string;
	    fingerprint: string;

	    static createFrom(source: any = {}) {
	        return new GlobalRedistributionApplyRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.authorizationId = source["authorizationId"];
	        this.fingerprint = source["fingerprint"];
	    }
	}
	export class GlobalRedistributionPlan {
	    authorizationId?: string;
	    revision: string;
	    ruleCount: number;
	    targetIds: string[];
	    reclaimChanges: number;
	    publishChanges: number;
	    blockers: Issue[];
	    fingerprint: string;

	    static createFrom(source: any = {}) {
	        return new GlobalRedistributionPlan(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.authorizationId = source["authorizationId"];
	        this.revision = source["revision"];
	        this.ruleCount = source["ruleCount"];
	        this.targetIds = source["targetIds"];
	        this.reclaimChanges = source["reclaimChanges"];
	        this.publishChanges = source["publishChanges"];
	        this.blockers = this.convertValues(source["blockers"], Issue);
	        this.fingerprint = source["fingerprint"];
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
	export class GlobalRedistributionPrepareRequest {
	    revision: string;

	    static createFrom(source: any = {}) {
	        return new GlobalRedistributionPrepareRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.revision = source["revision"];
	    }
	}
	export class ToolFileResult {
	    path: string;
	    status: string;
	    error?: string;

	    static createFrom(source: any = {}) {
	        return new ToolFileResult(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.status = source["status"];
	        this.error = source["error"];
	    }
	}
	export class ToolApplyResult {
	    id: string;
	    targetId: string;
	    tool: string;
	    files: ToolFileResult[];
	    status: string;

	    static createFrom(source: any = {}) {
	        return new ToolApplyResult(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.targetId = source["targetId"];
	        this.tool = source["tool"];
	        this.files = this.convertValues(source["files"], ToolFileResult);
	        this.status = source["status"];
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
	export class RuleReclaimImported {
	    settingIds: string[];
	    skillIds: string[];
	    mcpIds: string[];

	    static createFrom(source: any = {}) {
	        return new RuleReclaimImported(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.settingIds = source["settingIds"];
	        this.skillIds = source["skillIds"];
	        this.mcpIds = source["mcpIds"];
	    }
	}
	export class GlobalRedistributionResult {
	    id: string;
	    status: string;
	    phase: string;
	    createdAt: string;
	    targetIds: string[];
	    imported: RuleReclaimImported;
	    reclaimTargetResults: TargetApplyResult[];
	    reclaimToolResults: ToolApplyResult[];
	    publishTargetResults: TargetApplyResult[];
	    publishToolResults: ToolApplyResult[];
	    issues: Issue[];

	    static createFrom(source: any = {}) {
	        return new GlobalRedistributionResult(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.status = source["status"];
	        this.phase = source["phase"];
	        this.createdAt = source["createdAt"];
	        this.targetIds = source["targetIds"];
	        this.imported = this.convertValues(source["imported"], RuleReclaimImported);
	        this.reclaimTargetResults = this.convertValues(source["reclaimTargetResults"], TargetApplyResult);
	        this.reclaimToolResults = this.convertValues(source["reclaimToolResults"], ToolApplyResult);
	        this.publishTargetResults = this.convertValues(source["publishTargetResults"], TargetApplyResult);
	        this.publishToolResults = this.convertValues(source["publishToolResults"], ToolApplyResult);
	        this.issues = this.convertValues(source["issues"], Issue);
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
	export class IgnorePoolItemRequest {
	    revision: string;
	    id: string;

	    static createFrom(source: any = {}) {
	        return new IgnorePoolItemRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.revision = source["revision"];
	        this.id = source["id"];
	    }
	}

	export class ImportToolMCPServersRequest {
	    revision: string;
	    targetId: string;
	    tool: string;

	    static createFrom(source: any = {}) {
	        return new ImportToolMCPServersRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.revision = source["revision"];
	        this.targetId = source["targetId"];
	        this.tool = source["tool"];
	    }
	}
	export class InstalledSkill {
	    name: string;
	    description: string;
	    scope: string;
	    path: string;
	    linkTarget?: string;
	    packageId?: string;

	    static createFrom(source: any = {}) {
	        return new InstalledSkill(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.description = source["description"];
	        this.scope = source["scope"];
	        this.path = source["path"];
	        this.linkTarget = source["linkTarget"];
	        this.packageId = source["packageId"];
	    }
	}






	export class PlanRequest {
	    repositoryPaths?: string[];
	    ruleIds?: string[];
	    session?: EnvironmentFields;

	    static createFrom(source: any = {}) {
	        return new PlanRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.repositoryPaths = source["repositoryPaths"];
	        this.ruleIds = source["ruleIds"];
	        this.session = this.convertValues(source["session"], EnvironmentFields);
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

	export class PoolScanRequest {
	    roots?: string[];
	    revision: string;
	    sources?: string[];

	    static createFrom(source: any = {}) {
	        return new PoolScanRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.roots = source["roots"];
	        this.revision = source["revision"];
	        this.sources = source["sources"];
	    }
	}

	export class ReplacePoolItemRequest {
	    revision: string;
	    id: string;
	    adapter: string;
	    field: string;
	    value: string;
	    name?: string;
	    description?: string;
	    presetIds: string[];
	    deleteSource: boolean;

	    static createFrom(source: any = {}) {
	        return new ReplacePoolItemRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.revision = source["revision"];
	        this.id = source["id"];
	        this.adapter = source["adapter"];
	        this.field = source["field"];
	        this.value = source["value"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.presetIds = source["presetIds"];
	        this.deleteSource = source["deleteSource"];
	    }
	}

	export class RepositoryRecord {
	    id: string;
	    aliases: RepositoryAlias[];
	    matchingRuleIds?: string[];
	    winningSourceIds?: string[];
	    resolvedTargetHash?: string;
	    status?: string;
	    adapters: Record<string, AdapterState>;

	    static createFrom(source: any = {}) {
	        return new RepositoryRecord(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.aliases = this.convertValues(source["aliases"], RepositoryAlias);
	        this.matchingRuleIds = source["matchingRuleIds"];
	        this.winningSourceIds = source["winningSourceIds"];
	        this.resolvedTargetHash = source["resolvedTargetHash"];
	        this.status = source["status"];
	        this.adapters = this.convertValues(source["adapters"], AdapterState, true);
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
	export class ResolveRequest {
	    repoPath: string;
	    session?: EnvironmentFields;

	    static createFrom(source: any = {}) {
	        return new ResolveRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.repoPath = source["repoPath"];
	        this.session = this.convertValues(source["session"], EnvironmentFields);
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
	export class ResolvedField {
	    intent: FieldIntent;
	    source: Source;

	    static createFrom(source: any = {}) {
	        return new ResolvedField(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.intent = this.convertValues(source["intent"], FieldIntent);
	        this.source = this.convertValues(source["source"], Source);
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
	export class ResolvedEnvironment {
	    repoPath: string;
	    matchingRuleIds: string[];
	    git: Record<string, ResolvedField>;
	    codex: Record<string, ResolvedField>;

	    static createFrom(source: any = {}) {
	        return new ResolvedEnvironment(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.repoPath = source["repoPath"];
	        this.matchingRuleIds = source["matchingRuleIds"];
	        this.git = this.convertValues(source["git"], ResolvedField, true);
	        this.codex = this.convertValues(source["codex"], ResolvedField, true);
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

	export class ResolvedMCPSource {
	    mode: string;
	    resourceIds: string[];
	    managed: boolean;
	    exact: boolean;
	    policy: string;
	    source: Source;

	    static createFrom(source: any = {}) {
	        return new ResolvedMCPSource(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mode = source["mode"];
	        this.resourceIds = source["resourceIds"];
	        this.managed = source["managed"];
	        this.exact = source["exact"];
	        this.policy = source["policy"];
	        this.source = this.convertValues(source["source"], Source);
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
	export class ResourceScanRequest {
	    revision: string;
	    includeUser: boolean;
	    includeSystem: boolean;
	    targetIds: string[];
	    roots: string[];
	    maxDepth: number;

	    static createFrom(source: any = {}) {
	        return new ResourceScanRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.revision = source["revision"];
	        this.includeUser = source["includeUser"];
	        this.includeSystem = source["includeSystem"];
	        this.targetIds = source["targetIds"];
	        this.roots = source["roots"];
	        this.maxDepth = source["maxDepth"];
	    }
	}



	export class RestoreIgnoredPoolItemRequest {
	    revision: string;
	    adapter: string;
	    field: string;
	    value: string;
	    source?: ResourceSource;
	    name?: string;
	    description?: string;

	    static createFrom(source: any = {}) {
	        return new RestoreIgnoredPoolItemRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.revision = source["revision"];
	        this.adapter = source["adapter"];
	        this.field = source["field"];
	        this.value = source["value"];
	        this.source = this.convertValues(source["source"], ResourceSource);
	        this.name = source["name"];
	        this.description = source["description"];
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
	export class RollbackTargetRequest {
	    targetId: string;
	    applyId: string;

	    static createFrom(source: any = {}) {
	        return new RollbackTargetRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.targetId = source["targetId"];
	        this.applyId = source["applyId"];
	    }
	}

	export class SkillChange {
	    name: string;
	    path: string;
	    resourceId: string;
	    linkTarget: string;
	    operation: string;

	    static createFrom(source: any = {}) {
	        return new SkillChange(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.resourceId = source["resourceId"];
	        this.linkTarget = source["linkTarget"];
	        this.operation = source["operation"];
	    }
	}
	export class SkillPlan {
	    nativePath: string;
	    fingerprint: string;
	    desiredIds: string[];
	    changes: SkillChange[];
	    warnings: Issue[];
	    blockers: Issue[];

	    static createFrom(source: any = {}) {
	        return new SkillPlan(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.nativePath = source["nativePath"];
	        this.fingerprint = source["fingerprint"];
	        this.desiredIds = source["desiredIds"];
	        this.changes = this.convertValues(source["changes"], SkillChange);
	        this.warnings = this.convertValues(source["warnings"], Issue);
	        this.blockers = this.convertValues(source["blockers"], Issue);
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
	export class TargetPlan {
	    id: string;
	    purpose?: string;
	    revision: string;
	    fingerprint: string;
	    target: ManagedTarget;
	    effectivePresetId: string;
	    settingPlans: ChangePlan[];
	    observedSettingFingerprints: Record<string, string>;
	    skills: SkillPlan;
	    additionalSkills?: SkillPlan[];
	    warnings: Issue[];
	    blockers: Issue[];
	    authorizationRequired: boolean;

	    static createFrom(source: any = {}) {
	        return new TargetPlan(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.purpose = source["purpose"];
	        this.revision = source["revision"];
	        this.fingerprint = source["fingerprint"];
	        this.target = this.convertValues(source["target"], ManagedTarget);
	        this.effectivePresetId = source["effectivePresetId"];
	        this.settingPlans = this.convertValues(source["settingPlans"], ChangePlan);
	        this.observedSettingFingerprints = source["observedSettingFingerprints"];
	        this.skills = this.convertValues(source["skills"], SkillPlan);
	        this.additionalSkills = this.convertValues(source["additionalSkills"], SkillPlan);
	        this.warnings = this.convertValues(source["warnings"], Issue);
	        this.blockers = this.convertValues(source["blockers"], Issue);
	        this.authorizationRequired = source["authorizationRequired"];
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
	export class RuleApplyRequest {
	    ruleId: string;
	    plans: TargetPlan[];

	    static createFrom(source: any = {}) {
	        return new RuleApplyRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ruleId = source["ruleId"];
	        this.plans = this.convertValues(source["plans"], TargetPlan);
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
	export class RuleOperationItem {
	    id?: string;
	    name?: string;
	    provider?: string;
	    key?: string;
	    operation: string;
	    source?: string;
	    destination?: string;
	    reason?: string;

	    static createFrom(source: any = {}) {
	        return new RuleOperationItem(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.provider = source["provider"];
	        this.key = source["key"];
	        this.operation = source["operation"];
	        this.source = source["source"];
	        this.destination = source["destination"];
	        this.reason = source["reason"];
	    }
	}
	export class RuleOperationResourcePlan {
	    resourceKind: string;
	    supported: boolean;
	    reason?: string;
	    currentCount: number;
	    changeCount: number;
	    items: RuleOperationItem[];
	    warnings: Issue[];
	    blockers: Issue[];

	    static createFrom(source: any = {}) {
	        return new RuleOperationResourcePlan(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.resourceKind = source["resourceKind"];
	        this.supported = source["supported"];
	        this.reason = source["reason"];
	        this.currentCount = source["currentCount"];
	        this.changeCount = source["changeCount"];
	        this.items = this.convertValues(source["items"], RuleOperationItem);
	        this.warnings = this.convertValues(source["warnings"], Issue);
	        this.blockers = this.convertValues(source["blockers"], Issue);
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
	export class RuleOperationTargetPlan {
	    targetId: string;
	    path: string;
	    authorizationRequired: boolean;
	    resources: RuleOperationResourcePlan[];
	    nativeFingerprints: Record<string, string>;
	    warnings: Issue[];
	    blockers: Issue[];

	    static createFrom(source: any = {}) {
	        return new RuleOperationTargetPlan(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.targetId = source["targetId"];
	        this.path = source["path"];
	        this.authorizationRequired = source["authorizationRequired"];
	        this.resources = this.convertValues(source["resources"], RuleOperationResourcePlan);
	        this.nativeFingerprints = source["nativeFingerprints"];
	        this.warnings = this.convertValues(source["warnings"], Issue);
	        this.blockers = this.convertValues(source["blockers"], Issue);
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
	export class RuleScopeCapability {
	    resourceKind: string;
	    inspect: boolean;
	    reclaim: boolean;
	    publish: boolean;
	    reason?: string;

	    static createFrom(source: any = {}) {
	        return new RuleScopeCapability(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.resourceKind = source["resourceKind"];
	        this.inspect = source["inspect"];
	        this.reclaim = source["reclaim"];
	        this.publish = source["publish"];
	        this.reason = source["reason"];
	    }
	}
	export class TargetCapabilities {
	    git: boolean;
	    codex: boolean;
	    skills: boolean;
	    available: boolean;

	    static createFrom(source: any = {}) {
	        return new TargetCapabilities(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.git = source["git"];
	        this.codex = source["codex"];
	        this.skills = source["skills"];
	        this.available = source["available"];
	    }
	}
	export class RuleScopeTarget {
	    id: string;
	    kind: string;
	    path: string;
	    name?: string;
	    available: boolean;
	    effectiveSource: Source;
	    locations: TargetLocation[];
	    capabilities: TargetCapabilities;

	    static createFrom(source: any = {}) {
	        return new RuleScopeTarget(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.kind = source["kind"];
	        this.path = source["path"];
	        this.name = source["name"];
	        this.available = source["available"];
	        this.effectiveSource = this.convertValues(source["effectiveSource"], Source);
	        this.locations = this.convertValues(source["locations"], TargetLocation);
	        this.capabilities = this.convertValues(source["capabilities"], TargetCapabilities);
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
	export class TargetLocation {
	    path: string;
	    provider?: string;
	    role: string;

	    static createFrom(source: any = {}) {
	        return new TargetLocation(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.provider = source["provider"];
	        this.role = source["role"];
	    }
	}
	export class RuleScopeView {
	    id: string;
	    kind: string;
	    name: string;
	    path?: string;
	    recursive?: boolean;
	    protected: boolean;
	    authorizationRequired: boolean;
	    locations: TargetLocation[];
	    targets: RuleScopeTarget[];
	    capabilities: RuleScopeCapability[];

	    static createFrom(source: any = {}) {
	        return new RuleScopeView(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.kind = source["kind"];
	        this.name = source["name"];
	        this.path = source["path"];
	        this.recursive = source["recursive"];
	        this.protected = source["protected"];
	        this.authorizationRequired = source["authorizationRequired"];
	        this.locations = this.convertValues(source["locations"], TargetLocation);
	        this.targets = this.convertValues(source["targets"], RuleScopeTarget);
	        this.capabilities = this.convertValues(source["capabilities"], RuleScopeCapability);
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
	export class RuleOperationPreviewPlan {
	    revision: string;
	    operation: string;
	    scope: RuleScopeView;
	    targets: RuleOperationTargetPlan[];
	    warnings: Issue[];
	    blockers: Issue[];
	    fingerprint: string;
	    executable: boolean;

	    static createFrom(source: any = {}) {
	        return new RuleOperationPreviewPlan(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.revision = source["revision"];
	        this.operation = source["operation"];
	        this.scope = this.convertValues(source["scope"], RuleScopeView);
	        this.targets = this.convertValues(source["targets"], RuleOperationTargetPlan);
	        this.warnings = this.convertValues(source["warnings"], Issue);
	        this.blockers = this.convertValues(source["blockers"], Issue);
	        this.fingerprint = source["fingerprint"];
	        this.executable = source["executable"];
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
	export class RuleOperationPreviewRequest {
	    ruleId: string;
	    operation: string;
	    targetIds?: string[];
	    revision: string;

	    static createFrom(source: any = {}) {
	        return new RuleOperationPreviewRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ruleId = source["ruleId"];
	        this.operation = source["operation"];
	        this.targetIds = source["targetIds"];
	        this.revision = source["revision"];
	    }
	}


	export class RulePlanRequest {
	    ruleId: string;
	    targetIds?: string[];

	    static createFrom(source: any = {}) {
	        return new RulePlanRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ruleId = source["ruleId"];
	        this.targetIds = source["targetIds"];
	    }
	}
	export class RulePublishApplyRequest {
	    authorizationId: string;
	    fingerprint: string;

	    static createFrom(source: any = {}) {
	        return new RulePublishApplyRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.authorizationId = source["authorizationId"];
	        this.fingerprint = source["fingerprint"];
	    }
	}
	export class RulePublishPlan {
	    authorizationId?: string;
	    ruleId: string;
	    revision: string;
	    targetIds: string[];
	    preview: RuleOperationPreviewPlan;
	    fingerprint: string;

	    static createFrom(source: any = {}) {
	        return new RulePublishPlan(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.authorizationId = source["authorizationId"];
	        this.ruleId = source["ruleId"];
	        this.revision = source["revision"];
	        this.targetIds = source["targetIds"];
	        this.preview = this.convertValues(source["preview"], RuleOperationPreviewPlan);
	        this.fingerprint = source["fingerprint"];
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
	export class RuleReclaimApplyRequest {
	    authorizationId: string;
	    fingerprint: string;

	    static createFrom(source: any = {}) {
	        return new RuleReclaimApplyRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.authorizationId = source["authorizationId"];
	        this.fingerprint = source["fingerprint"];
	    }
	}

	export class RuleReclaimPlan {
	    authorizationId?: string;
	    ruleId: string;
	    revision: string;
	    targetIds: string[];
	    preview: RuleOperationPreviewPlan;
	    fingerprint: string;

	    static createFrom(source: any = {}) {
	        return new RuleReclaimPlan(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.authorizationId = source["authorizationId"];
	        this.ruleId = source["ruleId"];
	        this.revision = source["revision"];
	        this.targetIds = source["targetIds"];
	        this.preview = this.convertValues(source["preview"], RuleOperationPreviewPlan);
	        this.fingerprint = source["fingerprint"];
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
	export class RuleReclaimResult {
	    id: string;
	    ruleId: string;
	    operation: string;
	    status: string;
	    createdAt: string;
	    imported: RuleReclaimImported;
	    targetResults: TargetApplyResult[];
	    toolResults: ToolApplyResult[];
	    issues: Issue[];
	    preview: RuleOperationPreviewPlan;

	    static createFrom(source: any = {}) {
	        return new RuleReclaimResult(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.ruleId = source["ruleId"];
	        this.operation = source["operation"];
	        this.status = source["status"];
	        this.createdAt = source["createdAt"];
	        this.imported = this.convertValues(source["imported"], RuleReclaimImported);
	        this.targetResults = this.convertValues(source["targetResults"], TargetApplyResult);
	        this.toolResults = this.convertValues(source["toolResults"], ToolApplyResult);
	        this.issues = this.convertValues(source["issues"], Issue);
	        this.preview = this.convertValues(source["preview"], RuleOperationPreviewPlan);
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
	export class RuleScanState {
	    ruleId: string;
	    scanId?: string;
	    lastScanAt?: string;
	    warnings?: Issue[];

	    static createFrom(source: any = {}) {
	        return new RuleScanState(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ruleId = source["ruleId"];
	        this.scanId = source["scanId"];
	        this.lastScanAt = source["lastScanAt"];
	        this.warnings = this.convertValues(source["warnings"], Issue);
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

	export class RuleScopeInspectRequest {
	    ruleId: string;
	    targetIds?: string[];
	    revision?: string;

	    static createFrom(source: any = {}) {
	        return new RuleScopeInspectRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ruleId = source["ruleId"];
	        this.targetIds = source["targetIds"];
	        this.revision = source["revision"];
	    }
	}
	export class TargetInspection {
	    targetId: string;
	    settings: Snapshot[];
	    skills: InstalledSkill[];
	    skillPackages: SkillPackage[];
	    issues: Issue[];
	    skillCount: number;
	    entryTokens: number;

	    static createFrom(source: any = {}) {
	        return new TargetInspection(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.targetId = source["targetId"];
	        this.settings = this.convertValues(source["settings"], Snapshot);
	        this.skills = this.convertValues(source["skills"], InstalledSkill);
	        this.skillPackages = this.convertValues(source["skillPackages"], SkillPackage);
	        this.issues = this.convertValues(source["issues"], Issue);
	        this.skillCount = source["skillCount"];
	        this.entryTokens = source["entryTokens"];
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
	export class RuleScopeInspectResult {
	    revision: string;
	    scope: RuleScopeView;
	    targets: TargetInspection[];
	    fingerprint: string;

	    static createFrom(source: any = {}) {
	        return new RuleScopeInspectResult(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.revision = source["revision"];
	        this.scope = this.convertValues(source["scope"], RuleScopeView);
	        this.targets = this.convertValues(source["targets"], TargetInspection);
	        this.fingerprint = source["fingerprint"];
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


	export class SaveDefaultsRequest {
	    tools?: Record<string, ToolConfiguration>;
	    revision: string;
	    presetId?: string;
	    git?: Record<string, FieldIntent>;
	    codex?: Record<string, FieldIntent>;

	    static createFrom(source: any = {}) {
	        return new SaveDefaultsRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tools = this.convertValues(source["tools"], ToolConfiguration, true);
	        this.revision = source["revision"];
	        this.presetId = source["presetId"];
	        this.git = this.convertValues(source["git"], FieldIntent, true);
	        this.codex = this.convertValues(source["codex"], FieldIntent, true);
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
	export class SaveLaunchEnvPresetRequest {
	    revision: string;
	    id?: string;
	    name: string;
	    env: Record<string, string>;

	    static createFrom(source: any = {}) {
	        return new SaveLaunchEnvPresetRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.revision = source["revision"];
	        this.id = source["id"];
	        this.name = source["name"];
	        this.env = source["env"];
	    }
	}
	export class SaveMCPServerRequest {
	    revision: string;
	    server: MCPServer;

	    static createFrom(source: any = {}) {
	        return new SaveMCPServerRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.revision = source["revision"];
	        this.server = this.convertValues(source["server"], MCPServer);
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
	export class SavePoolItemRequest {
	    revision: string;
	    id?: string;
	    adapter?: string;
	    field?: string;
	    value?: string;
	    name?: string;
	    description?: string;

	    static createFrom(source: any = {}) {
	        return new SavePoolItemRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.revision = source["revision"];
	        this.id = source["id"];
	        this.adapter = source["adapter"];
	        this.field = source["field"];
	        this.value = source["value"];
	        this.name = source["name"];
	        this.description = source["description"];
	    }
	}
	export class SavePresetRequest {
	    launchEnv?: Record<string, string>;
	    tools?: Record<string, ToolConfiguration>;
	    revision: string;
	    id?: string;
	    name?: string;
	    description?: string;
	    git?: Record<string, FieldIntent>;
	    codex?: Record<string, FieldIntent>;
	    skillIds?: string[];

	    static createFrom(source: any = {}) {
	        return new SavePresetRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.launchEnv = source["launchEnv"];
	        this.tools = this.convertValues(source["tools"], ToolConfiguration, true);
	        this.revision = source["revision"];
	        this.id = source["id"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.git = this.convertValues(source["git"], FieldIntent, true);
	        this.codex = this.convertValues(source["codex"], FieldIntent, true);
	        this.skillIds = source["skillIds"];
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
	export class SaveRuleRequest {
	    tools?: Record<string, ToolConfiguration>;
	    revision: string;
	    id?: string;
	    name?: string;
	    path?: string;
	    recursive?: boolean;
	    autoDiscover?: boolean;
	    presetId?: string;
	    git?: Record<string, FieldIntent>;
	    codex?: Record<string, FieldIntent>;

	    static createFrom(source: any = {}) {
	        return new SaveRuleRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tools = this.convertValues(source["tools"], ToolConfiguration, true);
	        this.revision = source["revision"];
	        this.id = source["id"];
	        this.name = source["name"];
	        this.path = source["path"];
	        this.recursive = source["recursive"];
	        this.autoDiscover = source["autoDiscover"];
	        this.presetId = source["presetId"];
	        this.git = this.convertValues(source["git"], FieldIntent, true);
	        this.codex = this.convertValues(source["codex"], FieldIntent, true);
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
	export class SaveSettingFieldsRequest {
	    revision: string;
	    fields: SettingField[];

	    static createFrom(source: any = {}) {
	        return new SaveSettingFieldsRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.revision = source["revision"];
	        this.fields = this.convertValues(source["fields"], SettingField);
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
	export class SaveSkillDiscoveryPathsRequest {
	    revision: string;
	    paths: string[];

	    static createFrom(source: any = {}) {
	        return new SaveSkillDiscoveryPathsRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.revision = source["revision"];
	        this.paths = source["paths"];
	    }
	}


	export class SkillDiscoveryPathsView {
	    revision: string;
	    builtInPaths: string[];
	    customPaths: string[];

	    static createFrom(source: any = {}) {
	        return new SkillDiscoveryPathsView(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.revision = source["revision"];
	        this.builtInPaths = source["builtInPaths"];
	        this.customPaths = source["customPaths"];
	    }
	}




	export class SkillTokenEstimate {
	    skillId: string;
	    name: string;
	    contentHash: string;
	    entryTokens: number;
	    bodyTokens: number;
	    additionalTokens: number;
	    textFiles: number;
	    skippedFiles: number;
	    complete: boolean;
	    error?: string;

	    static createFrom(source: any = {}) {
	        return new SkillTokenEstimate(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.skillId = source["skillId"];
	        this.name = source["name"];
	        this.contentHash = source["contentHash"];
	        this.entryTokens = source["entryTokens"];
	        this.bodyTokens = source["bodyTokens"];
	        this.additionalTokens = source["additionalTokens"];
	        this.textFiles = source["textFiles"];
	        this.skippedFiles = source["skippedFiles"];
	        this.complete = source["complete"];
	        this.error = source["error"];
	    }
	}


	export class StateDocument {
	    applicationBatches?: ApplicationBatch[];
	    ruleOperations?: RuleReclaimResult[];
	    globalRedistributions?: GlobalRedistributionResult[];
	    version: number;
	    ruleScans: RuleScanState[];
	    repositories: RepositoryRecord[];
	    targetHistory: Record<string, Array<TargetApplyResult>>;

	    static createFrom(source: any = {}) {
	        return new StateDocument(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.applicationBatches = this.convertValues(source["applicationBatches"], ApplicationBatch);
	        this.ruleOperations = this.convertValues(source["ruleOperations"], RuleReclaimResult);
	        this.globalRedistributions = this.convertValues(source["globalRedistributions"], GlobalRedistributionResult);
	        this.version = source["version"];
	        this.ruleScans = this.convertValues(source["ruleScans"], RuleScanState);
	        this.repositories = this.convertValues(source["repositories"], RepositoryRecord);
	        this.targetHistory = Object.fromEntries(Object.entries(source["targetHistory"] ?? {}).map(([id, history]) => [id, ((history ?? []) as any[]).map(result => new TargetApplyResult(result))]));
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




	export class TargetInspectionRequest {
	    targetIds: string[];
	    metricsOnly?: boolean;

	    static createFrom(source: any = {}) {
	        return new TargetInspectionRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.targetIds = source["targetIds"];
	        this.metricsOnly = source["metricsOnly"];
	    }
	}


	export class TargetPlanRequest {
	    targetIds: string[];

	    static createFrom(source: any = {}) {
	        return new TargetPlanRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.targetIds = source["targetIds"];
	    }
	}
	export class TargetTokenEstimate {
	    source?: string;
	    targetId: string;
	    presetId: string;
	    managed: boolean;
	    skillCount: number;
	    entryTokens: number;
	    bodyTokens: number;
	    additionalTokens: number;
	    configTokens: number;
	    complete: boolean;
	    clients: ClientTokenEstimate[];
	    warnings: string[];

	    static createFrom(source: any = {}) {
	        return new TargetTokenEstimate(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.source = source["source"];
	        this.targetId = source["targetId"];
	        this.presetId = source["presetId"];
	        this.managed = source["managed"];
	        this.skillCount = source["skillCount"];
	        this.entryTokens = source["entryTokens"];
	        this.bodyTokens = source["bodyTokens"];
	        this.additionalTokens = source["additionalTokens"];
	        this.configTokens = source["configTokens"];
	        this.complete = source["complete"];
	        this.clients = this.convertValues(source["clients"], ClientTokenEstimate);
	        this.warnings = source["warnings"];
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
	export class TargetView {
	    target: ManagedTarget;
	    capabilities: TargetCapabilities;
	    locations: TargetLocation[];
	    effectivePresetId: string;
	    effectiveSource: Source;

	    static createFrom(source: any = {}) {
	        return new TargetView(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.target = this.convertValues(source["target"], ManagedTarget);
	        this.capabilities = this.convertValues(source["capabilities"], TargetCapabilities);
	        this.locations = this.convertValues(source["locations"], TargetLocation);
	        this.effectivePresetId = source["effectivePresetId"];
	        this.effectiveSource = this.convertValues(source["effectiveSource"], Source);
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

	export class TokenEstimateRequest {
	    scope?: string;
	    revision?: string;
	    skillIds?: string[];
	    targetId?: string;

	    static createFrom(source: any = {}) {
	        return new TokenEstimateRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.scope = source["scope"];
	        this.revision = source["revision"];
	        this.skillIds = source["skillIds"];
	        this.targetId = source["targetId"];
	    }
	}
	export class TokenEstimateResult {
	    revision: string;
	    method: string;
	    skills: SkillTokenEstimate[];
	    target?: TargetTokenEstimate;
	    availableSkills?: AvailableSkillTokenEstimate[];

	    static createFrom(source: any = {}) {
	        return new TokenEstimateResult(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.revision = source["revision"];
	        this.method = source["method"];
	        this.skills = this.convertValues(source["skills"], SkillTokenEstimate);
	        this.target = this.convertValues(source["target"], TargetTokenEstimate);
	        this.availableSkills = this.convertValues(source["availableSkills"], AvailableSkillTokenEstimate);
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


	export class ToolFilePlan {
	    createdParents?: string[];
	    path: string;
	    beforeFingerprint: string;
	    beforeExists: boolean;
	    beforeMode: number;
	    beforeContent: string;
	    afterContent: string;

	    static createFrom(source: any = {}) {
	        return new ToolFilePlan(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.createdParents = source["createdParents"];
	        this.path = source["path"];
	        this.beforeFingerprint = source["beforeFingerprint"];
	        this.beforeExists = source["beforeExists"];
	        this.beforeMode = source["beforeMode"];
	        this.beforeContent = source["beforeContent"];
	        this.afterContent = source["afterContent"];
	    }
	}

	export class ToolPlan {
	    purpose?: string;
	    environment?: Record<string, string>;
	    mcpSource: ResolvedMCPSource;
	    ruleId?: string;
	    id: string;
	    revision: string;
	    targetId: string;
	    presetId: string;
	    tool: string;
	    files: ToolFilePlan[];
	    blockers: Issue[];

	    static createFrom(source: any = {}) {
	        return new ToolPlan(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.purpose = source["purpose"];
	        this.environment = source["environment"];
	        this.mcpSource = this.convertValues(source["mcpSource"], ResolvedMCPSource);
	        this.ruleId = source["ruleId"];
	        this.id = source["id"];
	        this.revision = source["revision"];
	        this.targetId = source["targetId"];
	        this.presetId = source["presetId"];
	        this.tool = source["tool"];
	        this.files = this.convertValues(source["files"], ToolFilePlan);
	        this.blockers = this.convertValues(source["blockers"], Issue);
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
	export class ToolHistoryEntry {
	    ruleId?: string;
	    id: string;
	    targetId: string;
	    presetId: string;
	    tool: string;
	    createdAt: string;
	    status: string;
	    files: ToolFileResult[];
	    rolledBack: boolean;
	    plan: ToolPlan;

	    static createFrom(source: any = {}) {
	        return new ToolHistoryEntry(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ruleId = source["ruleId"];
	        this.id = source["id"];
	        this.targetId = source["targetId"];
	        this.presetId = source["presetId"];
	        this.tool = source["tool"];
	        this.createdAt = source["createdAt"];
	        this.status = source["status"];
	        this.files = this.convertValues(source["files"], ToolFileResult);
	        this.rolledBack = source["rolledBack"];
	        this.plan = this.convertValues(source["plan"], ToolPlan);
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

	export class ToolPlanRequest {
	    ruleId?: string;
	    targetId: string;
	    presetId: string;
	    tool: string;

	    static createFrom(source: any = {}) {
	        return new ToolPlanRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ruleId = source["ruleId"];
	        this.targetId = source["targetId"];
	        this.presetId = source["presetId"];
	        this.tool = source["tool"];
	    }
	}
	export class UpdateTargetRequest {
	    tools?: Record<string, ToolConfiguration>;
	    skillSource?: ResourceSelection;
	    mcpSources?: Record<string, ResourceSelection>;
	    revision: string;
	    id: string;
	    name?: string;
	    presetId?: string;
	    git?: Record<string, FieldIntent>;
	    codex?: Record<string, FieldIntent>;

	    static createFrom(source: any = {}) {
	        return new UpdateTargetRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tools = this.convertValues(source["tools"], ToolConfiguration, true);
	        this.skillSource = this.convertValues(source["skillSource"], ResourceSelection);
	        this.mcpSources = this.convertValues(source["mcpSources"], ResourceSelection, true);
	        this.revision = source["revision"];
	        this.id = source["id"];
	        this.name = source["name"];
	        this.presetId = source["presetId"];
	        this.git = this.convertValues(source["git"], FieldIntent, true);
	        this.codex = this.convertValues(source["codex"], FieldIntent, true);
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

export namespace runner {

	export class Status {
	    State: string;
	    PID: number;
	    ExitCode: number;

	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.State = source["State"];
	        this.PID = source["PID"];
	        this.ExitCode = source["ExitCode"];
	    }
	}

}

export namespace store {

	export class DetectionOption {
	    type: string;
	    command: string;
	    args: string[];

	    static createFrom(source: any = {}) {
	        return new DetectionOption(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.type = source["type"];
	        this.command = source["command"];
	        this.args = source["args"];
	    }
	}
	export class GroupItem {
	    projectId: string;
	    commandId: string;

	    static createFrom(source: any = {}) {
	        return new GroupItem(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.projectId = source["projectId"];
	        this.commandId = source["commandId"];
	    }
	}
	export class LaunchCommand {
	    id: string;
	    name: string;
	    command: string;
	    args: string[];
	    cwd: string;
	    env: Record<string, string>;
	    isDefault: boolean;

	    static createFrom(source: any = {}) {
	        return new LaunchCommand(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.command = source["command"];
	        this.args = source["args"];
	        this.cwd = source["cwd"];
	        this.env = source["env"];
	        this.isDefault = source["isDefault"];
	    }
	}
	export class LaunchGroup {
	    id: string;
	    name: string;
	    items: GroupItem[];

	    static createFrom(source: any = {}) {
	        return new LaunchGroup(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.items = this.convertValues(source["items"], GroupItem);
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
	export class Project {
	    id: string;
	    name: string;
	    path: string;
	    command: string;
	    args: string[];
	    cwd: string;
	    env: Record<string, string>;
	    detectedType: string;
	    autoDetected: boolean;
	    commands?: LaunchCommand[];
	    composeFile?: string;
	    detectionOptions?: DetectionOption[];
	    pinnedOrder?: number;

	    static createFrom(source: any = {}) {
	        return new Project(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.path = source["path"];
	        this.command = source["command"];
	        this.args = source["args"];
	        this.cwd = source["cwd"];
	        this.env = source["env"];
	        this.detectedType = source["detectedType"];
	        this.autoDetected = source["autoDetected"];
	        this.commands = this.convertValues(source["commands"], LaunchCommand);
	        this.composeFile = source["composeFile"];
	        this.detectionOptions = this.convertValues(source["detectionOptions"], DetectionOption);
	        this.pinnedOrder = source["pinnedOrder"];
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

