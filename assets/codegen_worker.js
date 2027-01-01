// Lazy code generation / export extras worker. Loaded only when the editor
// needs a generated-code preview, an export, or export extras, so the main
// WASM module stays small enough for a fast first paint.
let codegenReady = false;
let sdkIndexText = '';
let sdkIndexTask = null;
let buildTag = '';
const chunkCache = Object.create(null);

const CODEGEN_ASSET_CHUNK_FILES = {
  chip_catalog: 'chunks/chip_catalog.json.gz',
  templates: 'chunks/templates.json.gz',
  spl_f1: 'chunks/spl_f1.json.gz',
  hzk16: 'chunks/hzk16.bin.gz',
  codegen_templates: 'chunks/codegen_templates.json.gz',
  codegen_extras: 'chunks/codegen_extras.json.gz',
  drivers: 'chunks/drivers.json.gz',
  core_catalog: 'chunks/core_catalog.json.gz',
};

function codegenErrMsg(e, fallback) {
  return String((e && e.message) || e || fallback);
}

function isValidSDKIndexText(text) {
  if (!text || !text.trim()) return false;
  try {
    const list = JSON.parse(text);
    return Array.isArray(list) && list.length > 0;
  } catch (_) {
    return false;
  }
}

async function fetchSDKIndexText() {
  if (typeof DecompressionStream === 'function') {
    try {
      const res = await fetch('sdk/index.json.gz', { cache: 'no-cache' });
      if (res.ok) {
        const buf = await res.arrayBuffer();
        const u8 = new Uint8Array(buf);
        let text = '';
        if (u8.length >= 2 && u8[0] === 0x1f && u8[1] === 0x8b) {
          const stream = new Blob([buf]).stream().pipeThrough(new DecompressionStream('gzip'));
          text = await new Response(stream).text();
        } else {
          text = new TextDecoder().decode(buf);
        }
        if (isValidSDKIndexText(text)) return text;
      }
      if (res.body) { try { await res.body.cancel(); } catch (_) {} }
    } catch (_) {}
  }
  try {
    const res = await fetch('sdk/index.json', { cache: 'no-cache' });
    if (res.ok) {
      const text = await res.text();
      if (isValidSDKIndexText(text)) return text;
    }
  } catch (_) {}
  return '';
}

function ensureSDKIndexLoaded() {
  if (!sdkIndexTask) {
    sdkIndexTask = Promise.race([
      fetchSDKIndexText().catch(() => ''),
      new Promise((resolve) => setTimeout(() => resolve(''), 15000)),
    ]).then((text) => {
      sdkIndexText = isValidSDKIndexText(text) ? text : '';
      if (!sdkIndexText) sdkIndexTask = null;
      return sdkIndexText;
    });
  }
  return sdkIndexTask;
}

async function decodeGzipIfNeeded(buf) {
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

async function fetchAndDecodeCodegenChunk(kind) {
  if (kind === 'sdk_index') {
    const text = await ensureSDKIndexLoaded();
    if (!text) throw new Error('芯片支持包清单（SDK）加载失败，请检查网络后重试');
    return new Uint8Array([1]).buffer;
  }
  const rel = CODEGEN_ASSET_CHUNK_FILES[kind];
  if (!rel) throw new Error('未知资源分块：' + kind);
  const url = rel + (buildTag ? ('?v=' + encodeURIComponent(buildTag)) : '');
  let res;
  try {
    res = await fetch(url, { cache: 'default' });
  } catch (err) {
    const msg = codegenErrMsg(err, '');
    if (/failed to fetch|networkerror|load failed/i.test(msg)) {
      throw new Error('无法获取资源文件 ' + rel + '（' + msg + '）');
    }
    throw err;
  }
  if (!res.ok) throw new Error('HTTP ' + res.status + ' (' + rel + ')');
  const buf = await res.arrayBuffer();
  if (new Uint8Array(buf).length === 0) throw new Error('资源分块为空：' + rel);
  return await decodeGzipIfNeeded(buf);
}

function loadCodegenChunk(kind) {
  if (!chunkCache[kind]) {
    const p = fetchAndDecodeCodegenChunk(kind);
    chunkCache[kind] = p;
    p.catch(() => { if (chunkCache[kind] === p) delete chunkCache[kind]; });
  }
  return chunkCache[kind];
}

async function initCodegenWorker(msg) {
  // Data chunks use their own version so catalog/template-only updates keep
  // the cached worker WASM and only refresh the external JSON/binary data.
  buildTag = msg.dataVersion || msg.buildId || '';
  importScripts(msg.wasmExecURL || 'wasm_exec.js');

  // Go's init() reads the core catalog synchronously, so preload it before
  // go.run(instance) starts. Other chunks are fetched lazily by Go on demand.
  const coreCatalogPromise = loadCodegenChunk('core_catalog').then((buf) => {
    globalThis.__tilemcuCoreCatalogText = new TextDecoder().decode(new Uint8Array(buf));
  });
  const wasmPromise = (async () => {
    const res = await fetch(msg.wasmURL, { cache: 'default' });
    if (!res.ok) throw new Error('HTTP ' + res.status + ' (' + msg.wasmURL + ')');
    return await decodeGzipIfNeeded(await res.arrayBuffer());
  })();

  globalThis.tilemcuLoadAssetChunk = function (kind) {
    return loadCodegenChunk(kind);
  };
  globalThis.tilemcuGetSDKIndex = function () {
    return sdkIndexText || '';
  };
  globalThis.tilemcuFetchSDKPack = async function (id) {
    const packId = String(id || '').trim();
    if (!/^[A-Za-z0-9._-]+$/.test(packId)) {
      throw new Error('无效的 SDK 支持包 ID');
    }
    const res = await fetch('sdk/packs/' + encodeURIComponent(packId) + '.zip', { cache: 'default' });
    if (!res.ok) throw new Error('HTTP ' + res.status + ' (sdk/packs/' + packId + '.zip)');
    return new Uint8Array(await res.arrayBuffer());
  };

  // Warm the SDK index while the worker WASM is downloading/instantiating.
  ensureSDKIndexLoaded().catch(() => {});

  const [wasmBytes] = await Promise.all([wasmPromise, coreCatalogPromise]);
  const go = new Go();
  const result = await WebAssembly.instantiate(wasmBytes, go.importObject);
  const instance = result.instance || result;
  go.run(instance);
  for (let i = 0; i < 1000; i++) {
    if (typeof globalThis.tilemcuRunCodegenWorker === 'function') {
      codegenReady = true;
      // Kick off the remaining shared chunks in the background so the first
      // preview/export request usually hits a warm worker cache.
      for (const kind of ['chip_catalog', 'templates', 'spl_f1', 'hzk16', 'codegen_templates', 'codegen_extras', 'drivers']) {
        loadCodegenChunk(kind).catch(() => {});
      }
      return;
    }
    await new Promise((r) => setTimeout(r, 10));
  }
  throw new Error('代码生成模块初始化失败');
}

const pendingRequests = new Map();
globalThis.tilemcuCodegenWorkerDone = function (reqID, resultJSON) {
  const p = pendingRequests.get(String(reqID));
  if (!p) return;
  pendingRequests.delete(String(reqID));
  p.resolve(String(resultJSON));
};

self.onmessage = async (ev) => {
  const msg = ev.data || {};
  if (msg.type === 'init') {
    try {
      await initCodegenWorker(msg);
      self.postMessage({ type: 'ready' });
    } catch (e) {
      self.postMessage({ type: 'init-error', error: codegenErrMsg(e, '代码生成模块加载失败') });
    }
    return;
  }
  if (msg.type === 'run') {
    const id = String(msg.id);
    try {
      if (!codegenReady) throw new Error('代码生成模块尚未就绪');
      const promise = new Promise((resolve, reject) => {
        pendingRequests.set(id, { resolve, reject });
      });
      const ret = globalThis.tilemcuRunCodegenWorker(id, String(msg.req || ''));
      if (ret !== undefined && ret !== null) {
        // The Go handler normally returns undefined and calls back through
        // tilemcuCodegenWorkerDone; accept a direct string for compatibility.
        const p = pendingRequests.get(id);
        if (p) {
          pendingRequests.delete(id);
          p.resolve(String(ret));
        }
      }
      const result = await promise;
      self.postMessage({ id: msg.id, result });
    } catch (e) {
      pendingRequests.delete(id);
      self.postMessage({ id: msg.id, error: codegenErrMsg(e, '代码生成模块运行失败') });
    }
  }
};