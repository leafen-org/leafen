// Runs a Craft app's web build (ui/vendor: WordCraft, GridCraft and
// DeckCraft, MIT OR Apache-2.0) on this page's own canvas in the apps'
// "page host" mode: with data-host="page" on its canvas the app talks to the
// page in DOM events on that canvas — it says <app>:ready, <app>:save,
// <app>:dirty and <app>:failed, and the page hands it a file with
// <app>:open. That needs no frame of the app's own: the Craft apps' other way
// (their page in a frame of the host's, ?host=parent) never connects where
// the frames have no origin, as an app's frame in Leafen has none (tried
// 2026-11-29: no ready in 15 seconds). The WebAssembly is kept gzip-compressed
// in the package and unpacked here as it arrives.

const vendor = new URL("./vendor/", import.meta.url);

/**
 * The engine for each format: its build, as ui/vendor holds it, and the
 * Hangul fonts it is handed — the word processor and the presentations carry
 * no Hangul for a document's text (its glyphs drew as boxes), the
 * spreadsheet does. The word processor takes WOFF2, the Hangul app's copy of
 * Noto Sans KR (ui/fonts, which the executable keeps once), a sixth of the
 * presentations' size; the presentations take only TrueType or OpenType, the
 * published OpenType files (ui/vendor/noto-sans-kr-2.004, kept compressed).
 */
export const engines = {
  docx: { app: "wordcraft", version: "0.19.1", build: "9be594f245719563",
    hangul: ["fonts/NotoSansKR-Regular.woff2", "fonts/NotoSansKR-Bold.woff2"] },
  xlsx: { app: "gridcraft", version: "0.20.0", build: "acb53b913f21dfef", hangul: [] },
  pptx: { app: "deckcraft", version: "0.20.0", build: "be77e323bcc52491",
    hangul: ["vendor/noto-sans-kr-2.004/NotoSansKR-Regular.otf.gz", "vendor/noto-sans-kr-2.004/NotoSansKR-Bold.otf.gz"] },
};

/** Whether the browser can draw an engine at all: each needs WebGPU or WebGL2. */
export function canDraw() {
  if (navigator.gpu) return true;
  try {
    return Boolean(document.createElement("canvas").getContext("webgl2"));
  } catch {
    return false;
  }
}

/** Starts reading an engine's Hangul fonts, as base64 the engine takes them in. */
export function readHangulFonts(engine) {
  return Promise.all(engine.hangul.map(async (path) => {
    const answer = path.endsWith(".gz") ? await unpacked(path.replace(/^vendor\//u, ""), "font/otf")
      : await fetch(new URL(`./${path}`, import.meta.url));
    if (!answer.ok) throw new Error(`couldn't load ${path}: ${answer.status}`);
    const bytes = new Uint8Array(await answer.arrayBuffer());
    let binary = "";
    for (let at = 0; at < bytes.length; at += 0x8000) binary += String.fromCharCode(...bytes.subarray(at, at + 0x8000));
    return { name: path.split("/").at(-1).replace(/\.gz$/u, ""), data: btoa(binary) };
  }));
}

/**
 * Hands the engine the fonts read: the word processor takes them as a method
 * of its control channel, the presentations as a command. A font it refuses
 * leaves its text as it was.
 */
export async function addFonts(control, fonts) {
  for (const font of fonts) {
    await control.request("font.add", font).catch(() => control.execute("font.add", { data: font.data })).catch(() => undefined);
  }
}

/** A file of ui/vendor kept gzip-compressed, as a response unpacked as it arrives. */
export async function unpacked(path, type) {
  const answer = await fetch(new URL(path, vendor));
  if (!answer.ok || !answer.body) throw new Error(`couldn't load ${path}: ${answer.status}`);
  return new Response(answer.body.pipeThrough(new DecompressionStream("gzip")), { headers: { "Content-Type": type } });
}

/**
 * Starts a format's engine on canvas, each of its events going to the
 * handler of that name in `on` with the event's details. The handlers are
 * in place before the module starts, as the app says it is ready while it
 * is still starting. Settles once the module runs, with the app's own control
 * calls (window.<app>: request, execute, commands …).
 */
export async function startEngine(engine, canvas, on) {
  const { app, version, build } = engine;
  canvas.id = `${app}_canvas`;
  canvas.dataset.host = "page";
  for (const kind of ["ready", "save", "dirty", "failed"]) {
    canvas.addEventListener(`${app}:${kind}`, (event) => on[kind]?.(event.detail ?? {}));
  }
  const folder = `${app}-web-${version}/`;
  const glue = await import(new URL(`${folder}${app}-web-${build}.js`, vendor).href);
  await glue.default({ module_or_path: unpacked(`${folder}${app}-web-${build}_bg.wasm.gz`, "application/wasm") });
  return globalThis[app];
}

/**
 * Waits until the engine lists the file it was handed as open; fails once it
 * can't. An engine reads a file whole between two answers of its control
 * channel, so a file it goes on answering about without listing it is one it
 * couldn't read (a damaged one, which it doesn't say), as is one it shows a
 * message instead of. While it asks something (a dialog, such as for a
 * password) and in any case, it fails after a minute.
 */
export async function opened(control, name) {
  let missed = 0, since = 0;
  for (const until = performance.now() + 60_000; performance.now() < until;) {
    const { documents = [], message, dialog } = await control.uiInspect();
    if (documents.some((document) => document.path === name || document.title === name)) return;
    if (message && !dialog) break;
    if (!dialog) {
      missed += 1;
      since ||= performance.now();
      if (missed >= 20 && performance.now() - since >= 3_000) break;
    }
    await new Promise((resolve) => setTimeout(resolve, 50));
  }
  throw new Error("the editor couldn't open the file");
}

/** Hands the engine on canvas a file to open, once it said it is ready. */
export function openFile(engine, canvas, name, bytes) {
  canvas.dispatchEvent(new CustomEvent(`${engine.app}:open`, { detail: { name, bytes } }));
}
