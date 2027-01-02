// Lazy invite-poster worker: renders the 1080x1440 invitation poster and QR
// code off the main thread. The renderer, OpenType rasterizer and QR encoder
// stay out of tilemcu.wasm and this module loads only when the user opens the
// invite-poster dialog.
let posterReady = false;
let posterBuildTag = '';
let posterDataVersion = '';
const posterAssetCache = Object.create(null);
const posterPending = new Map();

function posterErrMsg(e, fallback) {
  return String((e && e.message) || e || fallback);
}

async function decodePosterGzipIfNeeded(buf) {
  const u8 = new Uint8Array(buf);
  if (u8.length >= 2 && u8[0] === 0x1f && u8[1] === 0x8b) {
    if (typeof DecompressionStream !== 'function') {
      throw new Error('当前浏览器不支持解压海报资源，请升级浏览器后重试');
    }
    const stream = new Blob([buf]).stream().pipeThrough(new DecompressionStream('gzip'));
    return await new Response(stream).arrayBuffer();
  }
  return buf;
}

globalThis.tilemcuLoadPosterAsset = function (name) {
  if (posterAssetCache[name]) return posterAssetCache[name];
  const p = (async () => {
    if (!/^[A-Za-z0-9_.-]+$/.test(String(name))) throw new Error('非法海报资源名：' + name);
    const rel = 'chunks/poster/' + name + '.gz';
    const ver = posterDataVersion || posterBuildTag;
    const url = rel + (ver ? ('?v=' + encodeURIComponent(ver)) : '');
    const res = await fetch(url, { cache: 'default' });
    if (!res.ok) throw new Error('HTTP ' + res.status + ' (' + rel + ')');
    const buf = await res.arrayBuffer();
    if (new Uint8Array(buf).length === 0) throw new Error('海报资源为空：' + rel);
    return await decodePosterGzipIfNeeded(buf);
  })();
  posterAssetCache[name] = p;
  p.catch(() => { if (posterAssetCache[name] === p) delete posterAssetCache[name]; });
  return p;
};

globalThis.tilemcuPosterWorkerDone = function (reqID, resultJSON) {
  const p = posterPending.get(String(reqID));
  if (!p) return;
  posterPending.delete(String(reqID));
  p.resolve(String(resultJSON));
};

async function initPosterWorker(msg) {
  posterBuildTag = msg.buildId || '';
  posterDataVersion = msg.dataVersion || posterBuildTag;
  importScripts(msg.wasmExecURL || 'wasm_exec.js');
  const res = await fetch(msg.wasmURL, { cache: 'default' });
  if (!res.ok) throw new Error('HTTP ' + res.status + ' (' + msg.wasmURL + ')');
  const wasmBytes = await decodePosterGzipIfNeeded(await res.arrayBuffer());
  const go = new Go();
  const result = await WebAssembly.instantiate(wasmBytes, go.importObject);
  const instance = result.instance || result;
  go.run(instance);
  for (let i = 0; i < 1000; i++) {
    if (typeof globalThis.tilemcuRunPosterWorker === 'function') {
      posterReady = true;
      return;
    }
    await new Promise((r) => setTimeout(r, 10));
  }
  throw new Error('邀请海报模块初始化失败');
}

self.onmessage = async (ev) => {
  const msg = ev.data || {};
  if (msg.type === 'init') {
    try {
      await initPosterWorker(msg);
      self.postMessage({ type: 'ready' });
    } catch (e) {
      self.postMessage({ type: 'init-error', error: posterErrMsg(e, '邀请海报模块加载失败') });
    }
    return;
  }
  if (msg.type === 'run') {
    const id = String(msg.id);
    try {
      if (!posterReady) throw new Error('邀请海报模块尚未就绪');
      const result = await new Promise((resolve, reject) => {
        posterPending.set(id, { resolve, reject });
        const ret = globalThis.tilemcuRunPosterWorker(id, String(msg.req || ''));
        if (ret !== undefined && ret !== null) {
          const p = posterPending.get(id);
          if (p) {
            posterPending.delete(id);
            p.resolve(String(ret));
          }
        }
      });
      self.postMessage({ id: id, result: result });
    } catch (e) {
      posterPending.delete(id);
      self.postMessage({ id: id, error: posterErrMsg(e, '邀请海报模块运行失败') });
    }
  }
};
