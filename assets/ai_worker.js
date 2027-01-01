// Lazy AI chat worker. Loaded only when the user sends a message, confirms a
// card, or asks AI to generate a layout. Prompt building, HTTP fetch, response
// recovery and project action application all live here so the first-paint
// main WASM module stays small.
let aiReady = false;
let buildTag = '';
const aiChunkCache = Object.create(null);

const AI_ASSET_CHUNK_FILES = {
  core_catalog: 'chunks/core_catalog.json.gz',
  chip_catalog: 'chunks/chip_catalog.json.gz',
  ai_prompts: 'chunks/ai_prompts.json.gz',
  project_templates: 'chunks/project_templates.json.gz',
};

function aiErrMsg(e, fallback) {
  return String((e && e.message) || e || fallback);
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

async function fetchAndDecodeAIChunk(kind) {
  const rel = AI_ASSET_CHUNK_FILES[kind];
  if (!rel) throw new Error('未知资源分块：' + kind);
  const url = rel + (buildTag ? ('?v=' + encodeURIComponent(buildTag)) : '');
  let res;
  try {
    res = await fetch(url, { cache: 'default' });
  } catch (err) {
    const msg = aiErrMsg(err, '');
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

function loadAIChunk(kind) {
  if (!aiChunkCache[kind]) {
    const p = fetchAndDecodeAIChunk(kind);
    aiChunkCache[kind] = p;
    p.catch(() => { if (aiChunkCache[kind] === p) delete aiChunkCache[kind]; });
  }
  return aiChunkCache[kind];
}

async function initAIWorker(msg) {
  buildTag = msg.dataVersion || msg.buildId || '';
  if (msg.pageURL) globalThis.tilemcuMainPageURL = String(msg.pageURL);
  importScripts(msg.wasmExecURL || 'wasm_exec.js');

  const coreCatalogPromise = loadAIChunk('core_catalog').then((buf) => {
    globalThis.__tilemcuCoreCatalogText = new TextDecoder().decode(new Uint8Array(buf));
  });
  const wasmPromise = (async () => {
    const res = await fetch(msg.wasmURL, { cache: 'default' });
    if (!res.ok) throw new Error('HTTP ' + res.status + ' (' + msg.wasmURL + ')');
    return await decodeGzipIfNeeded(await res.arrayBuffer());
  })();

  globalThis.tilemcuLoadAssetChunk = function (kind) {
    return loadAIChunk(kind);
  };

  // Warm the remaining chunks in parallel with WASM download/instantiation so
  // the first AI request usually starts immediately after initialization.
  const warmChunks = Promise.all([
    loadAIChunk('chip_catalog'),
    loadAIChunk('ai_prompts'),
    loadAIChunk('project_templates'),
  ]).catch(() => {});

  const [wasmBytes] = await Promise.all([wasmPromise, coreCatalogPromise]);
  const go = new Go();
  const result = await WebAssembly.instantiate(wasmBytes, go.importObject);
  const instance = result.instance || result;
  go.run(instance);
  for (let i = 0; i < 1000; i++) {
    if (typeof globalThis.tilemcuRunAIWorker === 'function') {
      aiReady = true;
      warmChunks.catch(() => {});
      return;
    }
    await new Promise((r) => setTimeout(r, 10));
  }
  throw new Error('AI 对话模块初始化失败');
}

const pendingRequests = new Map();
globalThis.tilemcuAIWorkerDone = function (reqID, resultJSON) {
  const p = pendingRequests.get(String(reqID));
  if (!p) return;
  pendingRequests.delete(String(reqID));
  p.resolve(String(resultJSON));
};

self.onmessage = async (ev) => {
  const msg = ev.data || {};
  if (msg.type === 'init') {
    try {
      await initAIWorker(msg);
      self.postMessage({ type: 'ready' });
    } catch (e) {
      self.postMessage({ type: 'init-error', error: aiErrMsg(e, 'AI 对话模块加载失败') });
    }
    return;
  }
  if (msg.type === 'run') {
    const id = String(msg.id);
    try {
      if (!aiReady) throw new Error('AI 对话模块尚未就绪');
      const promise = new Promise((resolve, reject) => {
        pendingRequests.set(id, { resolve, reject });
      });
      const ret = globalThis.tilemcuRunAIWorker(id, String(msg.req || ''));
      if (ret !== undefined && ret !== null) {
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
      self.postMessage({ id: msg.id, error: aiErrMsg(e, 'AI 对话模块运行失败') });
    }
  }
};