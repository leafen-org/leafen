// The first script of rhwp-studio's page in the Hangul Documents app (the
// build puts it there as leafen-bridge.js). When the app's frame and the
// studio's both have no origin — the app opened without an address of its
// own — the studio would refuse the app's handshake, which comes from the
// origin "null": it is handed on again with the page's address, and only the
// parent's (its ports go along, and everything after travels on them).
// IndexedDB, which such a frame can't open, is hidden so the studio keeps its
// recent files and history in memory.
//
// In any frame, each press that may change the document is told to the app
// at once ({ leafenStudio: "input", edit, escape }; edit when it puts in or
// takes out text, escape for the Escape key, which closes the app's window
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
    const typed = left?.isConnected ? left : document.querySelector('[aria-label="문서 편집 입력"]');
    typed?.focus({ preventScroll: true });
  };
  const tell = (edit, escape = false) => {
    try { window.parent.postMessage({ leafenStudio: "input", edit, escape }, "*"); } catch { /* the app looks again before long */ }
  };
  const typing = (event, key = String(event.key ?? "")) => event.isComposing || key === "Process" ||
    !event.metaKey && !event.ctrlKey && !event.altKey && (key.length === 1 || ["Backspace", "Delete", "Enter", "Tab"].includes(key));
  window.addEventListener("keydown", (event) => tell(typing(event), event.key === "Escape" && !event.isComposing && !event.repeat), true);
  for (const name of ["paste", "cut", "drop", "compositionend"]) window.addEventListener(name, () => tell(true), true);
  window.addEventListener("pointerup", () => tell(false), true);
  plainStatus();
  if (self.origin !== "null") return;
  try { Object.defineProperty(window, "indexedDB", { value: undefined, configurable: true }); } catch { /* left as it is */ }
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
      print: () => hand({ leafenStudio: "print", title: document.title, pages: pagesOf(printed) }),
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
