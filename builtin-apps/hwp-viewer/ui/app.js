// Opens a Hangul (HWP or HWPX) document a person opened from its file block,
// with rhwp (ui/vendor, MIT). Someone who may change the page edits it in
// rhwp-studio on a screen wider than a phone's — on a touch screen once they
// choose to, after reading — in the frame with no origin every app opens in,
// where the studio's bridge takes the handshake, and saving puts it back in
// its own format: an HWP that rhwp can't write back whole goes as HWPX, with
// a notice. What the studio prints and downloads, Leafen prints and
// downloads for it.
// Otherwise, or when the studio doesn't start, @rhwp/core draws its pages to
// read.
import { connect } from "./leafen-app-sdk.js";
import { nameScreen, shapedWords, sharedWords } from "./screen-words.js";
import { closeByEscape } from "./closing-key.js";
import { hasKeys, whenGivenKeys } from "./frame-keys.js";
import { filesByPage, handFilesTo, pageHandsFiles } from "./page-files.js";
import { showUnopened } from "./unopened.js";
import { hangulHeld, hangulShut } from "./hangulShut.js";
import { drawPage } from "./hangulWords.js";
import { fontsCome, fontsHere, fontsIn } from "./page-fonts.js";
import { openShut, shutAgain, tellPassword } from "./shut-file.js";
import { heldWords, holdBack, pagesToPrint } from "./held-back.js";

const VERSION = "0.9.2";
// How long nothing may come of a studio that doesn't answer: not while its engine still comes, on a slow line.
const STUDIO_WAIT_MS = 30_000;
const vendor = new URL("./vendor/", import.meta.url);
const studioUrl = new URL(`rhwp-studio-${VERSION}/index.html`, vendor).href;
const wasmUrl = new URL(`rhwp-studio-${VERSION}/assets/rhwp_bg.wasm`, vendor).href;
// The way to read the package's files by the page around, where it hands them over (page-files.js).
let byPage = null, handsFiles = false;
const root = document.getElementById("document");
const state = document.getElementById("state");
const bar = document.getElementById("bar");
const status = document.getElementById("status");
const saveButton = document.getElementById("save");
const editInstead = document.getElementById("editInstead");
// The app's words, in the person's language from Leafen's catalogs
// (appScreens, which Leafen hands its own apps as context.words;
// screen-words.js) once Leafen connects the frame; before it does, no
// language is known, and a frame that never connects says why in English,
// Leafen's own fallback.
let say = { failed: "This document couldn’t be opened." };
// The words said of a file that read but couldn't be opened (unopened.js).
let unopened = {};
// The window's Escape while the frame has the focus (closing-key.js).
let escape = null;
// After the bar's Save pressed with a mouse (the press takes the focus, ending what is being typed),
// or once the editor "편집기로 열기" opened is ready, the editor's caret has the
// focus again — its frame, and in it the input the studio types through
// (leafen-bridge.js) — so the next key lands there (2026-11-18: it went
// nowhere until the document was pressed). Focus elsewhere in Leafen stays.
const focusEditor = () => {
  const away = document.activeElement === document.body || bar.contains(document.activeElement);
  const frame = document.querySelector("#editor iframe");
  if (!hasKeys() || !away || !frame) return;
  frame.focus();
  frame.contentWindow?.postMessage({ leafenStudio: "focus" }, "*");
};
// A finger or a pen on the bar's Save leaves the studio its focus: Safari on an iPad puts the soft
// keyboard down as the focus leaves the studio's frame and raises it again only for a focus a tap
// makes, so the next letter after the save waited for a tap on the document (2026-11-19). The
// studio keeps what is being typed in its document, so the save holds it as shown and typing goes
// on. A mouse press still takes the focus and gets the caret back after the save.
let touchPress = false;
saveButton.addEventListener("pointerdown", (event) => { touchPress = event.pointerType !== "mouse"; });
saveButton.addEventListener("mousedown", (event) => { if (touchPress) event.preventDefault(); });
// Given the keys once the editor is there: else it takes them as it opens (edit, below).
whenGivenKeys(() => { if (!saveButton.hidden) focusEditor(); });
// Leafen gives the app's frame the focus back once its question about a newer version is
// answered (2026-11-19: the next key went to the window's close button). The focus that comes to
// the frame as a whole — nothing of the app's own has it, Save is busy saving, or the studio's
// frame still is the focused element, as a finger's Save leaves it — goes on to the studio's
// caret at once, so the next key lands there even before the save ends.
addEventListener("focus", (event) => {
  if (event.target !== window) return;
  setTimeout(() => {
    const frame = document.querySelector("#editor iframe"), now = document.activeElement;
    if (!frame || !(now === document.body || now === frame || now === saveButton && saveButton.disabled)) return;
    if (now === frame) frame.blur();
    focusEditor();
  });
});

try {
  const leafen = await connect();
  byPage = filesByPage(leafen.context);
  handsFiles = pageHandsFiles(leafen.context);
  say = shapedWords(leafen.context, { functions: { page: ["at", "of"] }, lists: [], keys: {} });
  unopened = sharedWords(leafen.context, "unopened");
  nameScreen(leafen.context);
  document.documentElement.dataset.theme = leafen.context.theme;
  leafen.onTheme((theme) => { document.documentElement.dataset.theme = theme; });
  escape = closeByEscape(leafen, { reading: () => document.getElementById("editor").hidden });
  const file = leafen.context.file;
  if (!file) {
    state.textContent = say.none;
  } else {
    state.textContent = say.loading;
    const read = await leafen.api("GET", `/files/${encodeURIComponent(file.fileId)}`);
    if (read.status !== 200 || !(read.body instanceof ArrayBuffer)) throw new Error(`read ${read.status}`);
    const bytes = new Uint8Array(read.body);
    // One a password keeps shut opens by it, asked for in place of its pages (shut-file.js).
    const kept = await hangulShut(bytes);
    if (kept === "distribution") throw Object.assign(new Error("saved for distribution"), { said: say.sealed.distribution });
    const shut = kept ? await openShut(await core(), bytes, { root, say: say.sealed, waiting: () => root.replaceChildren(state) }) : null;
    // A phone reads, by the screen Leafen says it is on: the frame's own width
    // doesn't say, as it may stand beside the sidebar (2026-11-14: 534px of an
    // 834px iPad). A wider touch screen reads first and offers the editor
    // (only a phone reads alone); a narrow
    // window on a computer edits as a wide one does (a 768px window with the
    // sidebar left the frame 498px, read only, 2026-11-06). A Leafen that
    // doesn't say has the device's screen tell a phone (under 600px).
    const touch = leafen.context.screen ? leafen.context.screen !== "desktop" : matchMedia("(hover: none) and (pointer: coarse)").matches;
    const phone = leafen.context.screen ? leafen.context.screen === "phone" : touch && Math.min(screen.width, screen.height) < 600;
    // The editor, or reading again with why when it doesn't start.
    const editing = async () => {
      try {
        await edit(leafen, file, bytes, shut?.password);
        return true;
      } catch (error) {
        state.dataset.error = String(error?.message ?? error);
        document.getElementById("editor").hidden = true;
        document.getElementById("editor").replaceChildren();
        root.hidden = false;
        return false;
      }
    };
    const drawn = shut?.doc ?? bytes;
    const held = hangulHeld(bytes);
    // One saved for distribution is read by everyone (held-back.js); and one whose password is too short to shut it by
    // again, which a save would leave open.
    if (held) {
      holdBack(root, held);
      const doc = await view(drawn, heldWords(say.held, held, file.canEdit));
      const print = document.getElementById("print");
      print.textContent = say.print;
      print.hidden = !file.canEdit || phone || held.printing;
      print.addEventListener("click", async () => {
        // Pressed first, and drawn after.
        print.disabled = true;
        await pagesToPrint(doc, held).then((pages) => leafen.printPages(pages, { title: file.name })).catch(() => leafen.notice(say.printFailed));
        print.disabled = false;
      });
    } else if (file.canEdit && !phone && shut?.short) {
      await view(drawn, say.sealed.short);
    } else if (file.canEdit && touch && !phone) {
      await view(drawn, say.touch, async () => {
        if (!await editing()) await view(drawn, say.noEditor);
      });
    } else if (!(file.canEdit && !touch && await editing())) {
      await view(drawn, file.canEdit && !phone ? say.noEditor : "");
    }
  }
} catch (error) {
  bar.hidden = true;
  document.getElementById("editor").hidden = true;
  root.hidden = false;
  root.replaceChildren(state);
  showUnopened(state, error?.said ?? say.failed, unopened, error?.unreadable ? "hangul" : "");
  state.dataset.error = String(error?.message ?? error);
}

// --- Reading -------------------------------------------------------------

// rhwp's core, ready to read with.
async function core() {
  const rhwp = await import(new URL(`rhwp-core-${VERSION}/rhwp.js`, vendor).href);
  // rhwp lays text out by widths the page measures.
  const context = document.createElement("canvas").getContext("2d");
  globalThis.measureTextWidth = (font, text) => {
    if (context.font !== font) context.font = font;
    return context.measureText(text).width;
  };
  await rhwp.default({ module_or_path: byPage ? byPage(wasmUrl) : wasmUrl });
  return rhwp;
}

// Draws the pages to read — of a file, or of one open already (a file its
// password opened) —, with a note on why in the bar and, given `editLater`,
// "편집기로 열기", which puts the pages away for the editor; answers the document open.
async function view(file, why, editLater) {
  let doc = file;
  if (file instanceof Uint8Array) try {
    doc = new (await core()).HwpDocument(file);
  } catch (error) {
    // Read whole, but not a document rhwp can make out: damaged, or another kind of file.
    throw Object.assign(error instanceof Error ? error : new Error(String(error)), { unreadable: true });
  }
  const count = doc.pageCount();
  state.remove();
  root.replaceChildren();
  root.classList.add("pages");
  bar.hidden = false;
  status.textContent = say.page(1, count);
  bar.querySelector(".note")?.remove();
  if (why) {
    const note = document.createElement("span");
    note.className = "note";
    note.textContent = why;
    editInstead.before(note);
  }
  editInstead.hidden = !editLater;
  editInstead.textContent = say.edit;
  editInstead.onclick = editLater ? () => {
    editInstead.hidden = true;
    bar.querySelector(".note")?.remove();
    removeEventListener("scroll", onScroll);
    near.disconnect();
    root.replaceChildren();
    void editLater().then(focusEditor);
  } : null;
  const pages = [];
  for (let index = 0; index < count; index += 1) {
    const page = document.createElement("div");
    page.className = "page";
    page.dataset.page = String(index + 1);
    pages.push(page);
  }
  root.append(...pages);
  // Pages draw as they come near.
  const near = new IntersectionObserver((entries) => {
    for (const entry of entries) {
      if (!entry.isIntersecting || entry.target.dataset.drawn) continue;
      entry.target.dataset.drawn = "1";
      drawn(doc, Number(entry.target.dataset.page) - 1, entry.target);
    }
  }, { rootMargin: "1200px 0px" });
  for (const page of pages) near.observe(page);
  let pending = false;
  function onScroll() {
    if (pending) return;
    pending = true;
    requestAnimationFrame(() => {
      pending = false;
      if (!root.contains(pages[0])) return;
      const top = bar.getBoundingClientRect().bottom + 8;
      const at = pages.find((page) => page.getBoundingClientRect().bottom > top);
      status.textContent = say.page(Number(at?.dataset.page ?? count), count);
    });
  }
  addEventListener("scroll", onScroll, { passive: true });
  return doc;
}

// Draws a page in the fonts it names (hangulWords.js): as its SVG meanwhile, where one of them still comes.
function drawn(doc, at, page) {
  const markup = doc.renderPageSvg(at), words = svgOf(markup), fonts = fontsIn(markup);
  if (fontsHere(fonts)) return drawPage(doc, at, page, words, undefined, 794);
  page.replaceChildren(words);
  void fontsCome(fonts).then(() => page.isConnected && drawPage(doc, at, page, words, undefined, 794));
}

// svgOf takes rhwp's drawing of a page as SVG elements, without anything that
// could run.
function svgOf(markup) {
  const parsed = new DOMParser().parseFromString(markup, "image/svg+xml");
  for (const element of parsed.querySelectorAll("script, foreignObject")) element.remove();
  for (const element of parsed.querySelectorAll("*")) {
    for (const attribute of [...element.attributes]) {
      if (/^on/iu.test(attribute.name) || /^\s*javascript:/iu.test(attribute.value)) element.removeAttribute(attribute.name);
    }
  }
  const svg = document.importNode(parsed.documentElement, true);
  svg.removeAttribute("height");
  svg.setAttribute("width", "100%");
  return svg;
}

// --- Editing -------------------------------------------------------------

// Opens the studio in its frame from files the page around Leafen's frame
// reads (page-files.js), whose browser keeps them: the studio's engine came
// again at every opening otherwise. hangul-frame.js, the frame's one script at
// first, opens it from them, as in the office's own Hangul editor.
async function openByPage(frame, address) {
  const script = await (await fetch(new URL("./hangul-frame.js", import.meta.url))).text();
  const loaded = new Promise((resolve) => frame.addEventListener("load", resolve, { once: true }));
  frame.srcdoc = `<!doctype html><html><head><script>${script}</script></head><body></body></html>`;
  await loaded;
  const opened = new Promise((resolve, reject) => {
    const hear = (event) => {
      const said = event.data?.leafenStudioFiles;
      if (event.source !== frame.contentWindow || (said !== "opened" && said !== "failed")) return;
      removeEventListener("message", hear);
      if (said === "opened") resolve();
      else reject(new Error("the editor's files didn't come"));
    };
    addEventListener("message", hear);
  });
  const { port1, port2 } = new MessageChannel();
  const folder = new URL("./", address).href;
  handFilesTo(port1, folder.slice(new URL("./", import.meta.url).href.length));
  // Light or dark as the page is, which the studio would take from the device.
  const theme = document.documentElement.dataset.theme;
  frame.contentWindow.postMessage({ leafenStudioFiles: { at: folder, search: address.search, theme } }, "*", [port2]);
  await opened;
}

// openStudio is @rhwp/editor's createEditor, but for a frame with no origin:
// the studio's frame has none either, so the handshake goes to it without
// naming an origin (its bridge takes it), and the rest travels on the
// handshake's ports.
async function openStudio(host) {
  const { RhwpEditor } = await import(new URL(`rhwp-editor-${VERSION}/index.js`, vendor).href);
  const { EditorTransport } = await import(new URL(`rhwp-editor-${VERSION}/transport.js`, vendor).href);
  const address = new URL(studioUrl);
  address.searchParams.set("renderer", "canvas2d");
  // The studio's embed profile: the app holds the one document, the page's,
  // so the studio opens, creates, compares or takes in by a drop no other
  // document its Save would then write over the page's file
  // (build-rhwp.mjs keeps its print, PDF, exports and Save, which go
  // through the app).
  address.searchParams.set("chrome", "embed");
  const frame = document.createElement("iframe");
  if (!handsFiles) frame.src = address.href;
  frame.style.cssText = "width: 100%; height: 100%; border: none;";
  frame.allow = "clipboard-read; clipboard-write";
  host.append(frame);
  // A page that says nothing more of the files it hands over gives way to reading too.
  if (handsFiles) await Promise.race([openByPage(frame, address), new Promise((_, reject) => setTimeout(() => reject(new Error("the editor's files didn't come in time")), STUDIO_WAIT_MS))]);
  else await new Promise((resolve) => frame.addEventListener("load", resolve, { once: true }));
  const transport = new EditorTransport(frame, address.href, {});
  transport._targetOrigin = "*";
  let timer = 0, fail = null;
  const late = new Promise((_, reject) => { fail = reject; });
  const wait = () => {
    clearTimeout(timer);
    timer = setTimeout(() => fail(new Error("the editor didn't start in time")), STUDIO_WAIT_MS);
  };
  const coming = (event) => event.source === frame.contentWindow && event.data?.leafenStudio === "coming" && wait();
  window.addEventListener("message", coming);
  wait();
  try {
    // A studio that doesn't answer gives way to reading before long.
    return await Promise.race([
      (async () => {
        await transport.connect();
        const editor = new RhwpEditor(frame, transport);
        await editor._waitReady();
        return editor;
      })(),
      late,
    ]);
  } catch (error) {
    transport.destroy();
    frame.remove();
    throw error;
  } finally {
    clearTimeout(timer);
    window.removeEventListener("message", coming);
  }
}

async function edit(leafen, file, bytes, password) {
  const host = document.getElementById("editor");
  host.hidden = false;
  root.hidden = true;
  // The bar takes its room first: appearing after the page is laid out, it
  // pushed the page's first line under the ruler.
  bar.hidden = false;
  saveButton.hidden = true;
  status.textContent = say.loading;
  const editor = await openStudio(host);
  if (password !== undefined) tellPassword(editor, password);
  await editor.loadFile(bytes.slice().buffer, file.name);
  // An HWPX file, or an HWP once saved as HWPX, stays HWPX.
  let hwpx = bytes[0] === 0x50 && bytes[1] === 0x4b;
  saveButton.hidden = false;
  saveButton.textContent = say.save;
  status.textContent = say.saved;
  // Whether there is anything unsaved: the studio counts every change.
  const changes = async () => (await editor.getDocumentState().catch(() => null))?.changeSeq;
  let savedAt = await changes();
  let failedAt;
  // Leafen asks before closing while there are unsaved changes.
  // From the first, "nothing": Leafen then keeps the version for a save with
  // nothing changed (2026-11-07).
  let toldUnsaved = null;
  const tellUnsaved = (unsaved) => {
    if (unsaved === toldUnsaved) return;
    toldUnsaved = unsaved;
    leafen.setUnsaved(unsaved).catch(() => undefined);
  };
  tellUnsaved(false);
  const look = async () => {
    const now = await changes();
    const unsaved = now !== undefined && now !== savedAt;
    if (saveButton.disabled) {
      // While saving only a change is told; the save says the rest.
      if (unsaved && now !== saving) tellUnsaved(true);
      return;
    }
    // A save that failed says so until something changes again.
    if (unsaved && now !== failedAt) status.textContent = say.unsaved;
    tellUnsaved(unsaved);
  };
  setInterval(() => void look(), 700);
  // The studio tells each press that may change the document as it comes
  // (leafen-bridge.js): typing or taking text out counts as unsaved at once,
  // and a look follows to see what it did; another press is looked at now,
  // unless something is unsaved already (2026-11-12: closing right after
  // typing lost the typing without a question).
  let soon = 0;
  addEventListener("message", (event) => {
    if (event.source !== editor.element.contentWindow || event.data?.leafenStudio !== "input") return;
    escape.heard(event.data.escape === true);
    if (event.data.edit === true) tellUnsaved(true);
    else if (toldUnsaved === true) return;
    clearTimeout(soon);
    soon = setTimeout(() => void look(), event.data.edit === true ? 250 : 0);
  });
  // What the save in progress holds.
  let saving;
  // The bar's Save, and the studio's own (its menu's and Ctrl+S): the file is the page's.
  const save = async () => {
    if (saveButton.disabled) return;
    saveButton.disabled = true;
    status.textContent = say.saving;
    saving = await changes();
    // Leafen keeps the version when the app says nothing is unsaved, so the
    // app says so now rather than at its next look (2026-11-07).
    tellUnsaved(saving !== undefined && saving !== savedAt);
    try {
      // One its password opened is shut by it again.
      const written = (format) => (password !== undefined ? shutAgain(editor, format, password) : format === "hwpx" ? editor.exportHwpx() : editor.exportHwp());
      let out, type = hwpx ? "application/hwp+zip" : "application/x-hwp", asHwpx = false;
      if (hwpx) {
        out = await written("hwpx");
      } else {
        // An HWP goes back as HWP only when rhwp reads its own writing back whole.
        const verify = await editor.exportHwpVerify().catch(() => null);
        if (verify?.recovered && verify.pageCountBefore === verify.pageCountAfter) {
          out = await written("hwp");
        } else {
          out = await written("hwpx");
          type = "application/hwp+zip";
          asHwpx = true;
        }
      }
      // The file keeps the block's name, but for the extension a change of format takes.
      const renamed = asHwpx ? `${file.name.replace(/\.hwp$/iu, "")}.hwpx` : undefined;
      const result = await leafen.saveFile(out, renamed ? { name: renamed, contentType: type } : { contentType: type });
      if (result.ok) {
        savedAt = saving;
        // A change made while saving stays unsaved.
        const now = await changes();
        tellUnsaved(now !== undefined && now !== savedAt);
        if (asHwpx) hwpx = true;
        // A copy kept is the file in view from now on, by its own name.
        await editor.notifySaved(renamed ?? result.copied?.name).catch(() => undefined);
        status.textContent = toldUnsaved ? say.unsaved : say.saved;
        if (asHwpx) leafen.notice(say.savedAsHwpx);
      } else if (result.conflict) {
        // The person settled a newer version in Leafen's own question.
        status.textContent = say.unsaved;
      } else {
        // A save that failed says so, not "not saved yet" (2026-10-16).
        failedAt = saving;
        status.textContent = say.notSaved;
        leafen.notice(say.notSavedNotice);
      }
    } catch {
      failedAt = saving;
      status.textContent = say.notSaved;
      leafen.notice(say.notSavedNotice);
    } finally {
      saveButton.disabled = false;
      focusEditor();
    }
  };
  saveButton.addEventListener("click", save);
  // What the studio would print or download, which its frame can't, Leafen
  // does for it (leafen-bridge.js): it prints the pages the studio drew, the
  // way the studio's own print and PDF would, and downloads the file of an
  // export or of "save as"; the studio's own Save is the bar's.
  addEventListener("message", (event) => {
    if (event.source !== editor.element.contentWindow) return;
    const { leafenStudio: kind, pages, title, blob, name } = event.data ?? {};
    if (kind === "print" && Array.isArray(pages)) {
      leafen.printPages(pages, { title: String(title ?? "") }).catch(() => leafen.notice(say.printFailed));
    } else if (kind === "download" && blob instanceof Blob) {
      leafen.downloadFile(blob, String(name ?? ""), { contentType: blob.type }).catch(() => leafen.notice(say.downloadFailed));
    } else if (kind === "save") {
      void save();
    }
  });
  // The document has the caret as it shows, so what is typed goes into it.
  focusEditor();
}
