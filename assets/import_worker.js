// Lazy project import worker: parses Keil/CMake/source folders picked in the
// browser and reverse-engineers C functions into visual blocks. Loaded only
// when the user imports a project, so the parser stays out of tilemcu.wasm.
let importReady = false;
let importBuildTag = '';
const importChunkCache = Object.create(null);

const IMPORT_CHUNK_FILES = {
  core_catalog: 'chunks/core_catalog.json.gz',
  chip_catalog: 'chunks/chip_catalog.json.gz',
  templates: 'chunks/templates.json.gz',
  spl_f1: 'chunks/spl_f1.json.gz',
  hzk16: 'chunks/hzk16.bin.gz',
  ai_prompts: 'chunks/ai_prompts.json.gz',
  codegen_templates: 'chunks/codegen_templates.json.gz',
  codegen_extras: 'chunks/codegen_extras.json.gz',
  project_templates: 'chunks/project_templates.json.gz',
  drivers: 'chunks/drivers.json.gz',
};

function importErrMsg(e, fallback) {
  return String((e && e.message) || e || fallback);
}

async function decodeImportGzipIfNeeded(buf) {
  const u8 = new Uint8Array(buf);
  if (u8.length >= 2 && u8[0] === 0x1f && u8[1] === 0x8b) {
    if (typeof DecompressionStream !== 'function') {
      throw new Error('当前浏览器不支持解压资源分块，请升级浏览器后重试');
    }
    const stream = new Blob([buf]).stream().pipeThrough(new DecompressionStream('gzip'));
    return await new Response(stream).arrayBuffer();
  }
  return buf;
}

function loadImportChunk(kind) {
  if (importChunkCache[kind]) return importChunkCache[kind];
  const rel = IMPORT_CHUNK_FILES[kind];
  if (!rel) return Promise.reject(new Error('未知资源分块：' + kind));
  const p = (async () => {
    const url = rel + (importBuildTag ? ('?v=' + encodeURIComponent(importBuildTag)) : '');
    const res = await fetch(url, { cache: 'default' });
    if (!res.ok) throw new Error('HTTP ' + res.status + ' (' + rel + ')');
    const buf = await res.arrayBuffer();
    if (new Uint8Array(buf).length === 0) throw new Error('资源分块为空：' + rel);
    return await decodeImportGzipIfNeeded(buf);
  })();
  importChunkCache[kind] = p;
  p.catch(() => { if (importChunkCache[kind] === p) delete importChunkCache[kind]; });
  return p;
}

async function initImportWorker(msg) {
  importBuildTag = msg.dataVersion || msg.buildId || '';
  importScripts(msg.wasmExecURL || 'wasm_exec.js');

  // Go's init() reads the core catalog synchronously before go.run().
  const coreCatalogPromise = loadImportChunk('core_catalog').then((buf) => {
    globalThis.__tilemcuCoreCatalogText = new TextDecoder().decode(new Uint8Array(buf));
  });
  const wasmPromise = (async () => {
    const res = await fetch(msg.wasmURL, { cache: 'default' });
    if (!res.ok) throw new Error('HTTP ' + res.status + ' (' + msg.wasmURL + ')');
    return await decodeImportGzipIfNeeded(await res.arrayBuffer());
  })();

  globalThis.tilemcuLoadAssetChunk = function (kind) {
    return loadImportChunk(kind);
  };

  const [wasmBytes] = await Promise.all([wasmPromise, coreCatalogPromise]);
  const go = new Go();
  const result = await WebAssembly.instantiate(wasmBytes, go.importObject);
  const instance = result.instance || result;
  go.run(instance);
  for (let i = 0; i < 1000; i++) {
    if (typeof globalThis.tilemcuRunImportWorker === 'function') {
      importReady = true;
      loadImportChunk('chip_catalog').catch(() => {});
      return;
    }
    await new Promise((r) => setTimeout(r, 10));
  }
  throw new Error('工程导入模块初始化失败');
}

const importPending = new Map();
globalThis.tilemcuImportWorkerDone = function (reqID, resultJSON) {
  const p = importPending.get(String(reqID));
  if (!p) return;
  importPending.delete(String(reqID));
  p.resolve(String(resultJSON));
};

self.onmessage = async (ev) => {
  const msg = ev.data || {};
  if (msg.type === 'init') {
    try {
      await initImportWorker(msg);
      self.postMessage({ type: 'ready' });
    } catch (e) {
      self.postMessage({ type: 'init-error', error: importErrMsg(e, '工程导入模块加载失败') });
    }
    return;
  }
  if (msg.type === 'run') {
    const id = String(msg.id);
    try {
      if (!importReady) throw new Error('工程导入模块尚未就绪');
      const promise = new Promise((resolve, reject) => {
        importPending.set(id, { resolve, reject });
      });
      const ret = globalThis.tilemcuRunImportWorker(id, String(msg.req || ''));
      if (ret !== undefined && ret !== null) {
        const p = importPending.get(id);
        if (p) {
          importPending.delete(id);
          p.resolve(String(ret));
        }
      }
      const result = await promise;
      self.postMessage({ id: msg.id, result });
    } catch (e) {
      importPending.delete(id);
      self.postMessage({ id: msg.id, error: importErrMsg(e, '工程导入模块运行失败') });
    }
  }
};