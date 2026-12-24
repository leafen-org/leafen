// The first script of rhwp-studio's page in the Hangul Documents app (the
// build puts it there as leafen-bridge.js). When the app's frame and the
// studio's both have no origin — the app opened without an address of its
// own — the studio would refuse the app's handshake, which comes from the
// origin "null": it is handed on again with the page's address, and only the
// parent's (its ports go along, and everything after travels on them).
// IndexedDB, which such a frame can't open, is hidden so the studio keeps its
// recent files and history in memory; so are localStorage and sessionStorage,
// which throw there, so its view commands (paragraph and layout marks, the
// toolbox, the zoom to the page) work and keep their settings until it closes.
//
// In any frame, each press that may change the document is told to the app
// at once ({ leafenStudio: "input", edit, escape }; edit when it puts in or
// takes out text of the document — not what is written in a box of the studio's
// own, Find's or its toolbar's, which changes nothing till it is pressed
// through, and is looked for then —, escape for the Escape key, which closes the app's window
// while the document is unused): the studio says what changed only when asked, and an app that asked
// now and then let a close right after typing go without asking about the
// unsaved typing (2026-11-12).
//
// The app's bar takes the focus out of the studio's frame (its Save), and
// Chrome leaves the studio's own focus on its body then, not on the input the
// studio types through, so the frame focused again took no keys (2026-11-18).
// The element that had the focus when it left is focused again when the app
// asks ({ leafenStudio: "focus" }), if nothing in the studio has it by then;
// with none, as when the document first shows, the field the studio types
// through: a hidden textarea, or on an iPad a contentEditable box, both named
// "문서 편집 입력".
//
// What was typed while the studio still opened its file, over the file's pages
// drawn to read, the app gives it as it takes their place
// ({ leafenStudio: "write", at, scroll, kept }; office-web's hangulAhead.ts):
// where the person had pressed — on the page that stands where theirs did, as
// the studio would have it pressed, else nowhere — or, with nothing pressed,
// where the document's caret is. Whether it went in is answered
// ({ leafenStudio: "written", done }).
//
// An Enter pressed within a letter being put together (Korean) makes its line:
// the studio dropped it, and lines typed in Korean ran together in one
// paragraph. No key is made here: where an input method keeps the Enter for
// itself, to settle a Japanese or Chinese word, no line comes of it.
//
// The studio's windows have the keys while they are up, and give them back to
// the document as they go (windowsHaveKeys, below), as most of its dialogs
// already do: some left them with the document behind them, so what was typed
// went into it, and Escape didn't close them; others, gone, left them nowhere.
//
// Leafen's changes in the studio's own code: a host's notifySaved with a new
// file name (an HWP saved as HWPX, a copy kept) also refreshes the status
// line, which kept the old name until the file was opened again; and where
// this bridge offers window.leafenHost (below), the studio's print, print
// preview, downloads and Save go through it (its embed profile, which the
// app opens it in, keeps them then), and "save as" downloads under the name
// just chosen without asking it again; its alert, confirm and prompt, which
// the browser drops in such a frame, show as dialogs of its own
// (studio-dialogs.ts). build-rhwp.mjs makes them in
// the studio's source before building it, and stops when that source no
// longer holds what they change.
(() => {
  if (window.parent === window) return;
  windowsHaveKeys();
  let left = null;
  window.addEventListener("focusout", (event) => { if (event.target instanceof Element) left = event.target; }, true);
  window.addEventListener("message", (event) => {
    if (event.source !== window.parent || event.data?.leafenStudio !== "focus") return;
    event.stopImmediatePropagation();
    const now = document.activeElement;
    if (!now || now === document.body) typedAgain();
  }, true);
  // What had the focus goes on taking the keys; with nothing typed in yet,
  // the field the studio types through.
  const typedAgain = () => {
    const typed = left?.isConnected ? left : field();
    typed?.focus({ preventScroll: true });
  };
  const field = () => document.querySelector('[aria-label="문서 편집 입력"]');
  const frame = () => new Promise((resolve) => { requestAnimationFrame(() => resolve()); setTimeout(resolve, 100); });
  // Whether a page is drawn where the pressed one was, once the studio is scrolled as that was.
  const pageAt = async ({ x, y, width, height }, { left, top }) => {
    const scrolls = document.querySelector("#scroll-container");
    const near = (one, other) => Math.abs(one - other) < 3;
    for (let tries = 0; scrolls && tries < 30; tries += 1) {
      scrolls.scrollTo(left, top);
      await frame();
      for (const page of document.querySelectorAll("canvas.document-page-canvas")) {
        const box = page.getBoundingClientRect();
        if (near(box.x, x) && near(box.y, y) && near(box.width, width) && near(box.height, height)) return true;
      }
    }
    return false;
  };
  const pressAt = async (x, y) => {
    const on = document.elementFromPoint(x, y);
    const at = { bubbles: true, cancelable: true, composed: true, view: window, clientX: x, clientY: y, button: 0, detail: 1, pointerId: 1, isPrimary: true, pointerType: "mouse" };
    for (const [type, Kind] of [["pointerdown", PointerEvent], ["mousedown", MouseEvent], ["pointerup", PointerEvent], ["mouseup", MouseEvent], ["click", MouseEvent]]) {
      on?.dispatchEvent(new Kind(type, { ...at, buttons: type.endsWith("down") ? 1 : 0 }));
    }
    await frame();
    await frame();
  };
  // Whether the caret stands in a page: not where a press chose a picture, over which what is typed would go.
  const caretIn = ({ x, y, width, height }) => {
    const box = document.querySelector(".caret")?.getBoundingClientRect();
    return Boolean(box?.height) && box.x >= x - 1 && box.x <= x + width + 1 && box.bottom >= y && box.y <= y + height;
  };
  const write = async ({ at, scroll, kept }) => {
    if (at) {
      if (!await pageAt(at.page, scroll)) return false;
      await pressAt(at.x, at.y);
      // It blinks: seen within one of its turns.
      for (const end = performance.now() + 1200; !caretIn(at.page); await frame()) if (performance.now() > end) return false;
    }
    const into = field();
    if (!into) return false;
    into.focus({ preventScroll: true });
    for (const one of kept) {
      // A frame that hasn't the keyboard yet takes no words by the browser's own command: the studio hears them as its field does.
      if (typeof one === "string" && "value" in into) {
        into.value = one;
        into.dispatchEvent(new InputEvent("input", { data: one, inputType: "insertText", bubbles: true }));
      } else if (typeof one === "string") document.execCommand("insertText", false, one);
      else for (const type of ["keydown", "keyup"]) into.dispatchEvent(new KeyboardEvent(type, { key: one.key, code: one.key, shiftKey: one.shiftKey, bubbles: true, cancelable: true }));
    }
    if (kept.length) tell(true);
    return true;
  };
  window.addEventListener("message", (event) => {
    if (event.source !== window.parent || event.data?.leafenStudio !== "write") return;
    event.stopImmediatePropagation();
    void write(event.data).catch(() => false).then((done) => window.parent.postMessage({ leafenStudio: "written", done }, "*"));
  }, true);
  // A file a password keeps shut: the page asked for it already, and gives it before the file
  // ({ leafenStudio: "password", password }, null for a file with none), for the window the studio
  // asks in, which would wait under the page's pages. Asked again, it is closed, and the opening
  // fails, for the page to say so. A page that tells nothing leaves the window to the person.
  let password;
  window.addEventListener("message", (event) => {
    if (event.source !== window.parent || event.data?.leafenStudio !== "password") return;
    event.stopImmediatePropagation();
    password = event.data.password;
  }, true);
  const answer = () => {
    const box = password === undefined ? null : document.getElementById("hwp-password-input");
    const open = box?.closest(".modal-overlay");
    if (!open) return;
    if (typeof password === "string") box.value = password;
    open.querySelector(password === null ? ".dialog-close" : ".dialog-btn-primary")?.click();
    password = null;
  };
  const answers = () => new MutationObserver(answer).observe(document.body, { childList: true });
  if (document.body) answers();
  else document.addEventListener("DOMContentLoaded", answers, { once: true });
  const tell = (edit, escape = false) => {
    try { window.parent.postMessage({ leafenStudio: "input", edit, escape }, "*"); } catch { /* the app looks again before long */ }
  };
  const typing = (event, key = String(event.key ?? "")) => event.isComposing || key === "Process" ||
    !event.metaKey && !event.ctrlKey && !event.altKey && (key.length === 1 || ["Backspace", "Delete", "Enter", "Tab"].includes(key));
  const ownBox = "input, textarea, select, button, [contenteditable], .modal-overlay, .cp-overlay, .find-dialog, .compare-dialog";
  const inDocument = ({ target }) => !(target instanceof Element) || target.matches('[aria-label="문서 편집 입력"]') || !target.closest(ownBox);
  window.addEventListener("keydown", (event) => tell(typing(event) && inDocument(event), event.key === "Escape" && !event.isComposing && !event.repeat), true);
  // The Enter that ends a letter being put together comes twice: as the input method's (229), then as the key itself,
  // on Windows in the same moment. The studio keeps the first to do once the letter is done, puts in no line for it,
  // and drops the key itself as that one come again: it hears the key itself alone.
  window.addEventListener("keydown", (event) => {
    if (event.code !== "Enter" || event.ctrlKey || event.metaKey || !(event.isComposing || event.keyCode === 229)) return;
    if (event.target instanceof Element && event.target.matches('[aria-label="문서 편집 입력"]')) event.stopImmediatePropagation();
  }, true);
  for (const name of ["paste", "cut", "drop", "compositionend"]) window.addEventListener(name, (event) => tell(inDocument(event)), true);
  window.addEventListener("pointerup", () => tell(false), true);
  // The studio's engine is megabytes: what of it has come is told to the app as it comes
  // ({ leafenStudio: "coming", bytes }), which waits on a slow line and gives up on a studio
  // that doesn't start, and can say how far it is.
  const fetched = window.fetch;
  window.fetch = async (input, options) => {
    const answer = await fetched.call(window, input, options);
    const address = String(input?.url ?? input).split(/[?#]/, 1)[0];
    if (!answer.ok || !answer.body || !address.endsWith(".wasm")) return answer;
    let bytes = 0;
    const counted = new TransformStream({
      transform(piece, out) {
        bytes += piece.byteLength;
        try { window.parent.postMessage({ leafenStudio: "coming", bytes }, "*"); } catch { /* nobody waits */ }
        out.enqueue(piece);
      },
    });
    return new Response(answer.body.pipeThrough(counted), { status: answer.status, headers: answer.headers });
  };
  plainStatus();
  if (self.origin !== "null") return;
  workersFromCopies((input, options) => fetched.call(window, input, options));
  try { Object.defineProperty(window, "indexedDB", { value: undefined, configurable: true }); } catch { /* left as it is */ }
  for (const name of ["localStorage", "sessionStorage"]) {
    try {
      void window[name];
    } catch {
      const kept = new Map();
      const memory = {
        get length() { return kept.size; },
        key: (at) => [...kept.keys()][at] ?? null,
        getItem: (key) => (kept.has(String(key)) ? kept.get(String(key)) : null),
        setItem: (key, value) => void kept.set(String(key), String(value)),
        removeItem: (key) => void kept.delete(String(key)),
        clear: () => kept.clear(),
      };
      try { Object.defineProperty(window, name, { value: memory, configurable: true }); } catch { /* left as it is */ }
    }
  }
  const address = new URL(location.href).origin;
  window.addEventListener("message", (event) => {
    if (event.origin !== "null" || event.source !== window.parent || event.leafenAgain) return;
    event.stopImmediatePropagation();
    const again = new MessageEvent("message", { data: event.data, origin: address, source: event.source, ports: [...event.ports] });
    again.leafenAgain = true;
    window.dispatchEvent(again);
  }, true);
  // Such a frame opens no window or print dialog and downloads nothing, and
  // the studio's print page there (print.html) has an origin of its own it
  // can't reach: the studio's print, its print preview, its downloads and its
  // Save ask this bridge instead (window.leafenHost, build-rhwp.mjs's change
  // to the studio), which hands them to the app — the pages to print and the
  // file to download go on to Leafen, and Save is the app's, as the file is
  // the page's.
  const hand = (data) => {
    try { window.parent.postMessage(data, "*"); } catch { /* nothing to hand it to */ }
  };
  // Each page the studio laid out to print: its drawing and its sheet's size
  // in millimetres, as the studio's print style gives it (else the
  // drawing's own size, at 96 pixels an inch).
  const pagesOf = (printed) => {
    const sizes = new Map();
    for (const [, name, width, height] of (printed.head.textContent ?? "").matchAll(/\.([\w-]+) \{ page: [^;]+; width: ([\d.]+)mm; height: ([\d.]+)mm; \}/gu)) {
      sizes.set(name, [Number(width), Number(height)]);
    }
    const mm = (px) => Math.round((parseFloat(px) * 25.4 / 96) * 1000) / 1000;
    return [...printed.querySelectorAll(".page")].flatMap((sheet) => {
      const svg = sheet.querySelector("svg");
      if (!svg) return [];
      const [width, height] = [...sheet.classList].map((name) => sizes.get(name)).find(Boolean)
        ?? [mm(svg.getAttribute("width")), mm(svg.getAttribute("height"))];
      return [{ svg: new XMLSerializer().serializeToString(svg), width, height }];
    });
  };
  // Where the studio lays its pages out to print, for its print and its PDF
  // alike: a document of its own with no window (a frame here would have an
  // origin of its own too), whose print hands the pages to the app under the
  // name the studio gives a PDF (its page's title while it prints). The print
  // window Leafen opens shows them before they print, so it is the studio's
  // print preview too.
  const printSurface = () => {
    const printed = document.implementation.createHTMLDocument("");
    // It is never drawn, so it has no fonts to wait for: its own would wait for good.
    Object.defineProperty(printed, "fonts", { value: { ready: Promise.resolve() } });
    const view = {
      requestAnimationFrame: (callback) => window.requestAnimationFrame(callback),
      print: () => {
        const title = document.title;
        const pages = pagesOf(printed).map(async (page) => ({ ...page, svg: await window.leafenFormulas.carried(page.svg) }));
        void Promise.all(pages).then((all) => hand({ leafenStudio: "print", title, pages: all }));
      },
      close: () => undefined,
    };
    return { frame: null, window: view, document: printed, dispose: () => undefined, close: () => undefined };
  };
  window.leafenHost = {
    printSurface,
    download: (blob, name) => hand({ leafenStudio: "download", blob, name: String(name ?? "") }),
    save: () => hand({ leafenStudio: "save" }),
  };
})();

// The studio's status line says, as it starts and reads the file, what it
// loads ("WASM 로딩 중...", "파일 로딩 40% - 폰트 준비 중..."), and once the
// file shows, how long laying it out took ("분기보고서.hwp — 1페이지
// (145.8ms)"): words for its makers, under the app's bar, which already
// says the document is opening. The line keeps what it says of the
// document — its name and pages — and nothing while it loads.
function plainStatus() {
  const loading = /^(?:파일 로딩 \d+% - .*|(?:CanvasKit|WASM|웹폰트) 로딩 중\.\.\.|(?:로컬 )?폰트 준비 중\.\.\.)$/u;
  const plain = (text) => (loading.test(text.trim()) ? "" : text.replace(/\s*\(\d+(?:\.\d+)?\s*ms\)\s*$/u, ""));
  const keep = (line) => {
    const text = line.textContent ?? "";
    const shown = plain(text);
    if (shown !== text) line.textContent = shown;
  };
  const found = new MutationObserver(() => {
    const line = document.getElementById("sb-message");
    if (!line) return;
    found.disconnect();
    keep(line);
    new MutationObserver(() => keep(line)).observe(line, { childList: true, characterData: true, subtree: true });
  });
  found.observe(document, { childList: true, subtree: true });
}

// The studio's windows — its dialogs over a dimmed page, and Find and the
// document's history, which the document can be worked beside — each appended
// to the page's body. One that comes has the keys, wherever they were: some
// of the studio's left them with the document (its paragraph shape, symbols
// and history; a menu pressed left them on nothing), so what was typed went
// into the document behind them. While one over a dimmed page is up, the
// document taking them back (a late focus of the studio's) gives them to it
// again. Escape that nothing in the studio answered closes the window it was
// pressed in, as its × does (the paragraph shape with nothing in it focused, the
// history). And once the last of them goes, keys left on nothing go to the
// document by the studio's own way back from a dialog (the event
// "rhwp-modal-dialog-closed"), else its typing field: closed, Find and the
// equation editor left them nowhere, and what was typed next was lost.
function windowsHaveKeys() {
  const windows = ".modal-overlay, .cp-overlay, .find-dialog, .compare-dialog";
  const dimming = ".modal-overlay, .cp-overlay";
  const typingField = '[aria-label="문서 편집 입력"]';
  // Where a window takes the keys: its first field to write or choose in, else its default button, else what takes them but its ×.
  const fields = "input:not([type=hidden]):not([type=radio]):not([type=checkbox]):not([type=button]):not(:disabled), textarea:not(:disabled), select:not(:disabled)";
  const takers = "input:not([type=hidden]):not(:disabled), textarea:not(:disabled), select:not(:disabled), button:not(:disabled), [tabindex]:not([tabindex='-1'])";
  const shown = (one) => one.getClientRects().length > 0;
  const topmost = () => [...document.querySelectorAll(windows)].filter(shown).at(-1) ?? null;
  const had = new WeakMap();
  const give = (open) => {
    const before = had.get(open);
    const to = before?.isConnected && open.contains(before) && shown(before) ? before
      : [...open.querySelectorAll(fields)].find(shown) ?? open.querySelector(".dialog-btn-primary")
        ?? [...open.querySelectorAll(takers)].find((one) => shown(one) && !one.matches(".dialog-close"));
    to?.focus({ preventScroll: true });
  };
  const free = () => !document.activeElement || document.activeElement === document.body;
  let up = new Set();
  const look = () => {
    const now = new Set([...document.querySelectorAll(windows)].filter(shown));
    const came = [...now].some((one) => !up.has(one));
    const went = [...up].some((one) => !now.has(one));
    up = now;
    const open = topmost();
    if (open && came && !open.contains(document.activeElement)) give(open);
    if (open || !went || !free() || !document.hasFocus()) return;
    document.dispatchEvent(new Event("rhwp-modal-dialog-closed"));
    if (free()) document.querySelector(typingField)?.focus({ preventScroll: true });
  };
  const watch = () => new MutationObserver(look).observe(document.body, { childList: true });
  if (document.body) watch();
  else document.addEventListener("DOMContentLoaded", watch, { once: true });
  window.addEventListener("focusin", (event) => {
    const open = topmost();
    if (!open || !(event.target instanceof Element)) return;
    if (open.contains(event.target)) had.set(open, event.target);
    else if (open.matches(dimming) && event.target.matches(typingField)) give(open);
  }, true);
  // A key pressed with the keys behind a dimming window is that window's.
  window.addEventListener("keydown", (event) => {
    const open = topmost();
    if (!open?.matches(dimming) || event.isComposing || !(event.target instanceof Element)) return;
    if (event.target === document.body || event.target.matches(typingField)) give(open);
  }, true);
  // Last of all, once the studio has had its say.
  window.addEventListener("keydown", (event) => {
    if (event.key !== "Escape" || event.isComposing || event.defaultPrevented) return;
    const open = topmost();
    if (open && (open.matches(dimming) || event.target instanceof Element && open.contains(event.target))) open.querySelector(".dialog-close")?.click();
  });
}

// A frame with no origin starts no worker from an address, not even one of
// its own folder's, and the studio starts two: the one that brings a PDF in
// and the one that runs a form's command button, which stopped at "Failed to
// construct 'Worker'". Each starts instead from a copy of its script made
// here (a classic worker: browsers refuse such a frame module workers),
// read as the frame reads the studio's other files — the office's page hands
// them over, an app's frame asks its own folder — and what the worker reads
// of its folder (the PDF worker's engine) goes through this page the same
// way. The studio's script finds its folder by its own address, which a
// copy doesn't have: the address it was asked at is written in for it.
// Until the copy has started, what the studio sends the worker waits here.
// `read` is the frame's own fetch, which says nothing of what it brings.
function workersFromCopies(read) {
  const Started = window.Worker;
  if (!Started) return;
  const where = (address) => new URL(String(address), location.href);
  // Hands one file of the worker's folder over the port as it comes: its status, its parts, its end.
  const handOver = async (port, folder, { id, address }) => {
    try {
      const wanted = where(address);
      if (!wanted.href.startsWith(folder) || wanted.search || wanted.hash) throw new Error("not the worker's folder");
      const answer = await read(wanted.href);
      port.postMessage({ id, status: answer.status, type: answer.headers.get("Content-Type") ?? "" });
      const reader = answer.body?.getReader();
      for (let part = await reader?.read(); part && !part.done; part = await reader?.read()) {
        const bytes = part.value.byteOffset === 0 && part.value.byteLength === part.value.buffer.byteLength ? part.value.buffer : part.value.slice().buffer;
        port.postMessage({ id, part: bytes }, [bytes]);
      }
      port.postMessage({ id, end: true });
    } catch {
      port.postMessage({ id, failed: true });
    }
  };
  window.Worker = class Worker extends EventTarget {
    #real = null;
    #waiting = [];
    #ended = false;
    #copy = "";
    onmessage = null;
    onmessageerror = null;
    onerror = null;
    constructor(address, options) {
      super();
      const wanted = where(address);
      if (!/^https?:$/u.test(wanted.protocol)) return new Started(address, options);
      for (const kind of ["message", "messageerror", "error"]) this.addEventListener(kind, (event) => this[`on${kind}`]?.call(this, event));
      const folder = new URL(".", wanted).href;
      void (async () => {
        const answer = await read(wanted.href);
        if (!answer.ok) throw new Error(`the worker's script didn't come (${answer.status})`);
        const script = (await answer.text()).replaceAll("self.location.href", JSON.stringify(wanted.href));
        if (this.#ended) return;
        const copy = URL.createObjectURL(new Blob([`(${readsThroughPage})(${JSON.stringify(folder)});\n`, script], { type: "text/javascript" }));
        const real = new Started(copy, { name: options?.name });
        this.#copy = copy;
        const { port1, port2 } = new MessageChannel();
        port1.onmessage = ({ data }) => void handOver(port1, folder, data);
        real.postMessage({ leafenWorkerReads: true }, [port2]);
        real.onmessage = (event) => this.dispatchEvent(new MessageEvent("message", { data: event.data, ports: [...event.ports] }));
        real.onmessageerror = () => this.dispatchEvent(new MessageEvent("messageerror"));
        real.onerror = (event) => {
          event.preventDefault();
          this.dispatchEvent(new ErrorEvent("error", { message: event.message, filename: wanted.href, lineno: event.lineno, colno: event.colno, error: event.error }));
        };
        this.#real = real;
        for (const sent of this.#waiting.splice(0)) real.postMessage(...sent);
      })().catch((error) => {
        if (!this.#ended) this.dispatchEvent(new ErrorEvent("error", { message: String(error?.message ?? error), filename: wanted.href, error }));
      });
    }
    postMessage(...sent) {
      if (this.#ended) return;
      if (this.#real) this.#real.postMessage(...sent);
      else this.#waiting.push(sent);
    }
    terminate() {
      this.#ended = true;
      this.#waiting = [];
      this.#real?.terminate();
      if (this.#copy) URL.revokeObjectURL(this.#copy);
    }
  };
}

// Runs first in such a worker, before the studio's script: what the worker
// fetches of its folder asks the page that started it, over the port that
// page sends first.
function readsThroughPage(folder) {
  let port = null;
  let count = 0;
  const waiting = new Map();
  self.addEventListener("message", (event) => {
    if (port || !event.data?.leafenWorkerReads || !event.ports[0]) return;
    event.stopImmediatePropagation();
    port = event.ports[0];
    port.onmessage = ({ data }) => {
      const one = waiting.get(data.id);
      if (!one) return;
      if ("status" in data) {
        one.head = true;
        one.answered(new Response(data.status === 204 ? null : one.body, { status: data.status, headers: { "Content-Type": data.type || "application/octet-stream" } }));
      } else if (data.part) {
        one.parts.enqueue(new Uint8Array(data.part));
      } else {
        waiting.delete(data.id);
        if (data.end) one.parts.close();
        else if (one.head) one.parts.error(new TypeError("Failed to fetch"));
        else one.failed(new TypeError("Failed to fetch"));
      }
    };
  });
  const fetched = self.fetch.bind(self);
  self.fetch = (input, options) => {
    const address = String(typeof input === "string" ? input : (input?.url ?? input));
    if (!port || (options?.method ?? input?.method ?? "GET") !== "GET" || !address.startsWith(folder)) return fetched(input, options);
    return new Promise((answered, failed) => {
      const id = (count += 1);
      const one = { answered, failed, head: false };
      one.body = new ReadableStream({ start: (parts) => void (one.parts = parts) });
      waiting.set(id, one);
      port.postMessage({ id, address });
    });
  };
}
