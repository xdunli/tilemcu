// Lazy IDE project writer worker. Loaded only when the user exports a project:
// the main WASM module no longer carries the Keil/IAR/CubeIDE/MounRiver/extra
// IDE project writers.
let ideReady = false;

async function initIDEWorker(msg) {
  importScripts(msg.wasmExecURL || 'wasm_exec.js');
  const res = await fetch(msg.wasmURL, { cache: 'default' });
  if (!res.ok) throw new Error('HTTP ' + res.status + ' (' + msg.wasmURL + ')');
  let buf = await res.arrayBuffer();
  const u8 = new Uint8Array(buf);
  if (u8.length >= 2 && u8[0] === 0x1f && u8[1] === 0x8b) {
    if (typeof DecompressionStream !== 'function') {
      throw new Error('当前浏览器不支持解压 IDE 导出模块，请升级浏览器后重试');
    }
    const stream = new Blob([buf]).stream().pipeThrough(new DecompressionStream('gzip'));
    buf = await new Response(stream).arrayBuffer();
  }
  const go = new Go();
  const result = await WebAssembly.instantiate(buf, go.importObject);
  const instance = result.instance || result;
  go.run(instance);
  for (let i = 0; i < 1000; i++) {
    if (typeof globalThis.tilemcuRunIDEWriter === 'function') {
      ideReady = true;
      return;
    }
    await new Promise((r) => setTimeout(r, 10));
  }
  throw new Error('IDE 导出模块初始化失败');
}

self.onmessage = async (ev) => {
  const msg = ev.data || {};
  if (msg.type === 'init') {
    try {
      await initIDEWorker(msg);
      self.postMessage({ type: 'ready' });
    } catch (e) {
      self.postMessage({ type: 'init-error', error: String((e && e.message) || e || 'IDE 导出模块加载失败') });
    }
    return;
  }
  if (msg.type === 'run') {
    try {
      if (!ideReady) throw new Error('IDE 导出模块尚未就绪');
      const result = globalThis.tilemcuRunIDEWriter(msg.req);
      self.postMessage({ id: msg.id, result: typeof result === 'string' ? result : String(result) });
    } catch (e) {
      self.postMessage({ id: msg.id, error: String((e && e.message) || e || 'IDE 导出模块运行失败') });
    }
  }
};