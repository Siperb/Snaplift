export namespace main {
	
	export class AuthResult {
	    ok: boolean;
	    path: string;
	    name: string;
	    looks_valid: boolean;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new AuthResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.path = source["path"];
	        this.name = source["name"];
	        this.looks_valid = source["looks_valid"];
	        this.error = source["error"];
	    }
	}
	export class ToolStatus {
	    name: string;
	    found: boolean;
	    path: string;
	    version: string;
	    via: string;
	
	    static createFrom(source: any = {}) {
	        return new ToolStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.found = source["found"];
	        this.path = source["path"];
	        this.version = source["version"];
	        this.via = source["via"];
	    }
	}
	export class EnvReport {
	    tools: Record<string, ToolStatus>;
	    ready: boolean;
	    platform: string;
	    app_dir: string;
	    hint: string;
	
	    static createFrom(source: any = {}) {
	        return new EnvReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tools = this.convertValues(source["tools"], ToolStatus, true);
	        this.ready = source["ready"];
	        this.platform = source["platform"];
	        this.app_dir = source["app_dir"];
	        this.hint = source["hint"];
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
	export class SnapInfo {
	    path: string;
	    name: string;
	    version: string;
	    arch: string;
	    arch_label: string;
	    size: number;
	    valid: boolean;
	    note: string;
	    source: string;
	    title: string;
	    summary: string;
	    base: string;
	    grade: string;
	    confinement: string;
	    license: string;
	    apps: string[];
	    icon: string;
	
	    static createFrom(source: any = {}) {
	        return new SnapInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.version = source["version"];
	        this.arch = source["arch"];
	        this.arch_label = source["arch_label"];
	        this.size = source["size"];
	        this.valid = source["valid"];
	        this.note = source["note"];
	        this.source = source["source"];
	        this.title = source["title"];
	        this.summary = source["summary"];
	        this.base = source["base"];
	        this.grade = source["grade"];
	        this.confinement = source["confinement"];
	        this.license = source["license"];
	        this.apps = source["apps"];
	        this.icon = source["icon"];
	    }
	}
	
	export class UploadResult {
	    code: number;
	    arch: string;
	
	    static createFrom(source: any = {}) {
	        return new UploadResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.arch = source["arch"];
	    }
	}

}

