export namespace main {
	
	export class PDFInfo {
	    path: string;
	    name: string;
	    pageCount: number;
	    size: number;
	    cancelled: boolean;
	
	    static createFrom(source: any = {}) {
	        return new PDFInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.pageCount = source["pageCount"];
	        this.size = source["size"];
	        this.cancelled = source["cancelled"];
	    }
	}
	export class ProcessResult {
	    inputPath: string;
	    outputPath: string;
	    originalPages: number;
	    remainingPages: number;
	    removedPages: number;
	    cancelled: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ProcessResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.inputPath = source["inputPath"];
	        this.outputPath = source["outputPath"];
	        this.originalPages = source["originalPages"];
	        this.remainingPages = source["remainingPages"];
	        this.removedPages = source["removedPages"];
	        this.cancelled = source["cancelled"];
	    }
	}
	export class WatermarkResult {
	    inputPath: string;
	    outputPath: string;
	    pageCount: number;
	    removedCount: number;
	    affectedPages: number;
	    cancelled: boolean;
	
	    static createFrom(source: any = {}) {
	        return new WatermarkResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.inputPath = source["inputPath"];
	        this.outputPath = source["outputPath"];
	        this.pageCount = source["pageCount"];
	        this.removedCount = source["removedCount"];
	        this.affectedPages = source["affectedPages"];
	        this.cancelled = source["cancelled"];
	    }
	}
	export class WatermarkScan {
	    inputPath: string;
	    pageCount: number;
	    watermarkCount: number;
	    affectedPages: number;
	
	    static createFrom(source: any = {}) {
	        return new WatermarkScan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.inputPath = source["inputPath"];
	        this.pageCount = source["pageCount"];
	        this.watermarkCount = source["watermarkCount"];
	        this.affectedPages = source["affectedPages"];
	    }
	}

}

