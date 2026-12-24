// Opens a Word, Excel or PowerPoint file (docx, xlsx, pptx) a person opened
// from a page in WordCraft, GridCraft or DeckCraft (craft-host.js), each
// drawing the document and its own bars on this page's canvas. Someone who
// may change the page edits it: the light view (light.js, Leafen's file
// preview's) shows the file while the editor loads, and the editor takes its
// place with the file open and what was being read still in view
// (handover.js). The app's Save puts it back in its own format through
// Leafen's save, which asks how to keep it when someone saved first. A phone,
// a browser that can't draw the engines (they need WebGPU or WebGL2) and a
// file the engine couldn't open get the light view to read instead; a wider
// touch screen and a narrow window get it first, with the editor a press away.
import { connect } from "./leafen-app-sdk.js";
import { lightWords, showLight } from "./light.js";
import { nameScreen, shapedWords, sharedWords } from "./screen-words.js";
import { showUnopened } from "./unopened.js";
import { addFonts, canDraw, engines, opened, openFile, readFilesWith, readFonts, startEngine } from "./craft-host.js";
import { readFontFilesWith } from "./light-fonts.js";
import { filesByPage } from "./page-files.js";
import { watchCellEditing } from "./cell-editing.js";
import { closeOpeningMessage } from "./opening-message.js";
import { keepInside } from "./outside.js";
import { fitEngine, keepOneDocument, nameInAddress, regionsOf } from "./engine-fit.js";
import { cutTitle, undoButtons } from "./engine-title.js";
import { forEngine } from "./date-pictures.js";
import { savingState } from "./saving.js";
import { keepOriginal, keepWords } from "./keep-original.js";
import { keepParts } from "./keep-parts.js";
import { closeByEscape } from "./closing-key.js";
import { hasKeys, whenGivenKeys } from "./frame-keys.js";
import { openShut } from "./light-shut.js";
import { blank, readPlace, showPlace, watchReading } from "./handover.js";
import { keysWaitForPress, showPressed, watchPresses } from "./pressed-place.js";
import { sheetZoom } from "./sheet-zoom.js";

const state = document.getElementById("state");
const bar = document.getElementById("bar");
const status = document.getElementById("status");
const editInstead = document.getElementById("editInstead");
const saveButton = document.getElementById("save");
const stage = document.getElementById("stage");
const canvas = document.getElementById("engine");
// The light view, which goes once the editor takes its place.
const page = document.getElementById("light");
const tabs = document.getElementById("sheets");
// An engine that hasn't said it is ready by then reads the file instead.
const ENGINE_WAIT_MS = 90_000;
// The engine starts once the light view shows the file, so its download takes
// no bandwidth from it, or after this long: a long document's drawing doesn't
// hold it back.
const ENGINE_HELD_MS = 1500;
// How long the engine has to hand over its save of the file untouched (keep-parts.js).
const UNTOUCHED_WAIT_MS = 30_000;
const contentTypes = {
  docx: "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
  xlsx: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
  pptx: "application/vnd.openxmlformats-officedocument.presentationml.presentation",
};
// The app's words, in the person's language from Leafen's catalogs
// (appScreens, which Leafen hands its own apps as context.words;
// screen-words.js), the light view's among them (shared.light), over the
// question about keeping the original's own (keep-original.js) for a Leafen
// whose catalogs don't have them yet. Before Leafen connects the frame no
// language is known, and a frame that never connects says why in English.
let say = { failed: "This document couldn’t be opened." };
// The words said of a file that read but couldn't be opened (unopened.js), and the file's format.
let unopened = {}, ext = "";
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
// Whether the editor has the file open and shows it.
const editing = () => !stage.hidden && !stage.classList.contains("behind");

try {
  const leafen = await connect();
  // The engines and the fonts come by the page around, whose browser keeps them from one opening to the next.
  const byPage = filesByPage(leafen.context);
  if (byPage) {
    readFilesWith(byPage);
    readFontFilesWith(byPage);
  }
  const korean = String(leafen.context.locale).startsWith("ko");
  say = { ...(korean ? lightWords.ko : lightWords.en), ...(korean ? keepWords.ko : keepWords.en), ...sharedWords(leafen.context, "light"),
    ...shapedWords(leafen.context, { functions: { slide: ["at", "of"] }, lists: [], keys: {} }) };
  unopened = sharedWords(leafen.context, "unopened");
  nameScreen(leafen.context);
  document.documentElement.dataset.theme = leafen.context.theme;
  // The sheet zoom's menu, while it is open, has Escape to itself (sheet-zoom.js).
  const escape = closeByEscape(leafen, { reading: () => !editing() && !document.querySelector(".zoomMenu") });
  const file = leafen.context.file;
  if (!file) {
    state.textContent = say.none;
  } else {
    state.textContent = say.loading;
    ext = /\.(docx|xlsx|pptx)$/iu.exec(file.name)?.[1]?.toLowerCase()
      ?? Object.keys(contentTypes).find((key) => contentTypes[key] === file.contentType) ?? "";
    if (!ext) throw new Error("not an Office file");
    // One a password keeps shut opens by it, asked for in place of the file (light-shut.js), and is saved shut by it again.
    let seal = async (bytes) => bytes;
    const reading = leafen.api("GET", `/files/${encodeURIComponent(file.fileId)}`).then(async (read) => {
      if (read.status !== 200 || !(read.body instanceof ArrayBuffer)) throw new Error(`read ${read.status}`);
      const opened = await openShut(ext, new Uint8Array(read.body), {
        root: document.body, say: { title: say.sealedTitle, body: say.sealedBody, wrong: say.sealedWrong, password: say.sealedPassword, open: say.sealedOpen, unknown: say.sealedUnknown },
        asked: (now) => document.body.classList.toggle("asking", now),
        // The keys come to the box as the window shows, or as Leafen gives them back.
        keys: (take) => {
          if (hasKeys()) take();
          whenGivenKeys(take);
          addEventListener("focus", (event) => { if (event.target === window && document.activeElement === document.body) setTimeout(take); });
        },
      });
      if (opened.seal) seal = opened.seal;
      return opened.seal ? opened.bytes.buffer : read.body;
    });
    // Why the file is shown with the light view, on the bar before what the view says of its place.
    let note = "", watch = null;
    const tell = (why) => {
      note = why;
      bar.hidden = false;
      status.textContent = why;
    };
    // An Excel file's zoom at the bar's end while the light view shows it; the editor has its own.
    let zoom = null;
    const dropZoom = () => {
      zoom?.remove();
      zoom = null;
    };
    // A file read whole that the light view can't make out is damaged, or another kind of file (unopened.js).
    // In the faces the engines draw it with, which this package has (light-fonts.js): lines break where the editor's do.
    // A workbook's numbers as the person's region writes them, as the engine draws them after (engine-fit.js).
    const draw = () => reading.then((bytes) => showLight(ext, new Uint8Array(bytes), say, { root: page, tabs, editorFonts: true,
      region: { locale: regionsOf(leafen.context.locale)[0] }, place: (text) => { if (page.isConnected) status.textContent = `${note} · ${text}`; } })
      .catch((error) => { throw Object.assign(error instanceof Error ? error : new Error(String(error)), { unreadable: true }); }))
      .then((view) => {
        dropZoom();
        if (!view?.zoomTo || !page.isConnected) return;
        zoom = sheetZoom(say, view.zoomTo, { opening: () => escape.taken() });
        bar.append(zoom.element);
      });
    // Keys go to what shows: the editor once it has the file, else the light
    // view, which they scroll. Only while the window has the focus, which is
    // never taken from Leafen around it.
    const focusView = () => {
      if (!hasKeys()) return;
      if (editing()) canvas.focus({ preventScroll: true });
      else if (page.isConnected && !page.hidden) (page.querySelector(".grid") ?? page).focus({ preventScroll: true });
    };
    // A frame given the focus, as the window opens or after Leafen's question
    // about a newer version, gives it on: the frame alone focused left the next
    // key nowhere.
    addEventListener("focus", (event) => {
      if (event.target === window) setTimeout(() => { if (document.activeElement === document.body) focusView(); });
    });
    whenGivenKeys(() => { if (document.activeElement === document.body) focusView(); });
    page.tabIndex = -1;
    // The light view to read, with the editor a press away where it has one.
    const light = async (why, edit) => {
      tell(why);
      state.hidden = true;
      stage.hidden = true;
      if (edit) {
        editInstead.hidden = false;
        editInstead.textContent = say.edit;
        editInstead.onclick = () => {
          editInstead.hidden = true;
          tell(say.opening);
          focusView();
          watch = watchReading(page);
          void edit(Promise.resolve(true));
        };
      }
      await draw();
      focusView();
    };
    // The light view while the editor loads: true once it shows the file,
    // false where it has nothing to show — a new, empty document would look
    // like an editor that takes no keys, so that one waits for the editor.
    const lightFirst = async () => {
      // Said only over a view there is to read.
      tell(say.opening);
      bar.hidden = true;
      watch = watchReading(page);
      watchPresses(ext, page, tabs, (place) => { pressed = place; });
      // Unseen until drawn whole, so a view with nothing to show never flashes.
      page.style.visibility = "hidden";
      const drawn = await draw().then(() => page.isConnected && !blank(ext, page, tabs), () => false);
      page.style.visibility = "";
      // Nothing to show, or the editor came first.
      if (!drawn) {
        dropZoom();
        page.replaceChildren();
        page.hidden = true;
        tabs.hidden = true;
        return false;
      }
      state.hidden = true;
      bar.hidden = false;
      focusView();
      return true;
    };
    // The editor takes the place of whatever showed, with its Save where the person may change the page.
    const reveal = ({ control, saving }) => {
      watch?.stop();
      page.remove();
      tabs.remove();
      dropZoom();
      editInstead.hidden = true;
      state.hidden = true;
      stage.classList.remove("behind");
      if (file.canEdit) {
        const save = ext === "xlsx" ? watchCellEditing({ control, canvas, saving }) : () => control.execute("file.save");
        // The bar's Save leaves the engine its focus, so the next key lands in the document.
        saveButton.hidden = false;
        saveButton.textContent = say.save;
        saveButton.addEventListener("pointerdown", (event) => event.preventDefault());
        saveButton.addEventListener("mousedown", (event) => event.preventDefault());
        saveButton.onclick = () => { void save().catch(() => undefined); };
        undoButtons(control, { undo: document.querySelector("#undo"), redo: document.querySelector("#redo") }, say);
        void cutTitle(control, canvas, ext);
      }
      status.textContent = "";
      bar.hidden = !file.canEdit;
      focusView();
    };
    // Where the person last pressed in the light view (null where nothing tells): what they type next goes there.
    let pressed;
    // The editor, put in the place of the light view (`shown`, once it shows the
    // file) when it has the file open; where it can't, the light view reads.
    const editor = async (shown) => {
      try {
        const loaded = await load(leafen, file, ext, reading, shown, (bytes) => seal(bytes));
        if (await Promise.race([shown, Promise.resolve(false)])) {
          // Shown where the person reads, once they rest, and again if they went on meanwhile.
          for (let tries = 0; tries < 3; tries += 1) {
            await watch.rest();
            const before = watch.last();
            await showPlace(ext, loaded.control, readPlace(ext, page, tabs)).catch(() => undefined);
            if (watch.last() === before) break;
          }
        }
        const there = pressed === undefined || Boolean(pressed) && await showPressed(ext, loaded.control, canvas, pressed);
        reveal(loaded);
        if (!there) keysWaitForPress(canvas, () => tell(say.pressWhere));
        keepOneDocument(loaded.control, canvas, ext, loaded.name, () => leafen.notice(say.newElsewhere).catch(() => undefined));
        if (ext === "xlsx") await closeOpeningMessage(loaded.control, canvas).catch(() => undefined);
        // A message still shown keeps Escape, which dismisses it.
        const { message, dialog } = await loaded.control.uiInspect().catch(() => ({}));
        if (message || dialog) escape.taken();
      } catch (error) {
        // The engine didn't start or open the file: the light view reads it instead.
        state.dataset.error = String(error?.message ?? error);
        watch?.stop();
        stage.hidden = true;
        if (await shown) tell(say.fallback);
        else await light(say.fallback);
      }
    };
    // A phone reads. A wider touch screen reads first and offers the editor,
    // as a narrow window on a computer does: the engines' bars need the width.
    const kind = screenKind(leafen.context);
    const narrow = matchMedia("(max-width: 640px)").matches;
    // Someone who may not change the page reads it: the engines have no way to open a file only to read.
    if (!(await canDraw())) await light(say.fallback);
    else if (kind === "phone" || !file.canEdit) await light(say.reading);
    else if (kind === "touch") await light(say.touch, editor);
    else if (narrow) await light(say.narrow, editor);
    else await editor(lightFirst());
  }
} catch (error) {
  bar.hidden = true;
  stage.hidden = true;
  state.hidden = false;
  showUnopened(state, error?.said ?? say.failed, unopened, error?.unreadable ? ext : "");
  state.dataset.error = String(error?.message ?? error);
}

// The screen Leafen says it is on (context.screen): a phone, a wider touch
// screen or a desktop. The frame's own width doesn't say, as it may stand
// beside the sidebar; a Leafen that doesn't say has the device's screen tell
// a phone (under 600px) instead.
function screenKind(context) {
  if (context.screen === "phone" || context.screen === "touch" || context.screen === "desktop") return context.screen;
  if (!matchMedia("(hover: none) and (pointer: coarse)").matches) return "desktop";
  return Math.min(screen.width, screen.height) < 600 ? "phone" : "touch";
}

// Runs the format's engine with the file, behind what shows until `shown`:
// the Hangul fonts handed to it and then the file once it says it is ready,
// in the person's language and Leafen's theme; what its Save hands over saved
// in the file's own format (savingState) — asking first where that would lose
// formatting the engine can't keep (keepOriginal) —, an export to PDF printed and other
// exports downloaded; its ways out turned off (outside.js). Answers its
// control and the saving state once it lists the file as open; fails when it
// can't start, open the file, or says so (no WebGPU or WebGL2 after all).
async function load(leafen, file, ext, reading, shown, seal) {
  const engine = engines[ext];
  // The engine reads a document's format from its name, so a name without it gains it.
  let name = file.name.toLowerCase().endsWith(`.${ext}`) ? file.name : `${file.name}.${ext}`;
  // A copy kept in place of the file takes its name in the engine's title: the
  // word processor renames its document (its Save hands it over under that
  // name from then on); the spreadsheet and the presentations have no way to,
  // and the bar names the copy instead (saving.js).
  const copied = async (copy) => {
    if (ext !== "docx") return false;
    await globalThis[engine.app].execute("file.rename", { name: copy });
    name = copy.toLowerCase().endsWith(`.${ext}`) ? copy : `${copy}.${ext}`;
    return true;
  };
  const keep = keepOriginal({ ext, reading, say, canCopy: file.canSaveCopy === true });
  // What the engine doesn't write back, kept as the file had it (keep-parts.js),
  // against the engine's save of the file untouched, which goes nowhere else.
  const parts = keepParts({ ext, original: reading });
  let untouched = null, changed = false;
  const saving = savingState({ leafen, say, status, saveButton, contentType: contentTypes[ext], copied, keep, parts, seal });
  // A PDF the engine prints, or exports, Leafen prints, where it can be kept
  // as a PDF too — the spreadsheet's with its text in fonts that have it,
  // asking the engine which of its cells are bold.
  const printable = engine.printable ?? ((pdf) => pdf);
  const print = (bytes) => (bytes ? Promise.resolve(printable(new Uint8Array(bytes), globalThis[engine.app])).then((pdf) => leafen.printDocument(pdf)) : Promise.reject(new Error("no PDF")))
    .catch(() => leafen.notice(say.printFailed)).catch(() => undefined);
  let moreFonts = () => undefined;
  const handOver = ({ name: handed, bytes, export: exported }) => {
    if (untouched) return untouched(bytes);
    if (!bytes) return;
    const kind = /\.([a-z0-9]+)$/iu.exec(String(handed ?? ""))?.[1]?.toLowerCase();
    // Another document in the engine — a new one, or this one under another
    // name — isn't saved over the page's file.
    if (kind === ext && !exported && String(handed).toLowerCase() !== name.toLowerCase()) {
      return leafen.notice(say.openElsewhere).catch(() => undefined);
    }
    if (kind === ext && !exported) {
      moreFonts();
      return saving.save(bytes);
    }
    // A PDF prints — the presentations' Print hands one over — where it can
    // be kept as a PDF; any other export, or a copy, Leafen downloads, as the
    // frame can't. A Leafen without downloads for apps says where to get the file.
    if (kind === "pdf") return print(bytes);
    const named = String(handed ?? "").split(/[\\/]/u).pop() || name;
    const made = kind === ext ? seal(new Uint8Array(bytes)) : Promise.resolve(new Uint8Array(bytes));
    return made.then((made) => leafen.downloadFile(made, named)).catch((error) =>
      leafen.notice(error?.code === "LEAFEN_APP_BRIDGE_UNKNOWN_CALL" ? say.exportElsewhere : say.downloadFailed)).catch(() => undefined);
  };
  keepInside(leafen, say);
  // The engines read the screen's language and theme from the page's address as they start.
  history.replaceState(history.state, "", `?${new URLSearchParams({ lang: leafen.context.locale, theme: leafen.context.theme })}`);
  const unnamed = nameInAddress(ext, leafen.context);
  await Promise.race([shown, sleep(ENGINE_HELD_MS)]);
  // Under what shows, at the size it will have, out of the keys' and pointer's reach.
  stage.classList.add("behind");
  stage.hidden = false;
  const fonts = reading.then((bytes) => readFonts(ext, bytes, leafen.context.locale)).catch(() => null);
  const readied = reading.then((bytes) => forEngine(ext, bytes)).catch(() => null);
  let isReady = null, fail = null;
  const ready = new Promise((resolve) => { isReady = resolve; });
  const broke = new Promise((_, reject) => { fail = reject; });
  broke.catch(() => undefined);
  let timer = 0;
  const wait = () => {
    clearTimeout(timer);
    timer = setTimeout(() => fail(new Error("the editor didn't start")), ENGINE_WAIT_MS);
  };
  wait();
  startEngine(engine, canvas, {
    // While it still comes, on a slow line, it is waited for.
    coming: wait,
    ready: () => isReady(),
    failed: ({ error }) => fail(new Error(String(error ?? "the editor couldn't start"))),
    dirty: ({ dirty }) => {
      if (!dirty) return;
      changed = true;
      saving.changed();
    },
    save: handOver,
    print,
  }).catch(fail);
  try {
    // The engine says it is ready while its module is still starting.
    await Promise.race([ready, broke]);
  } finally {
    clearTimeout(timer);
    unnamed();
  }
  const bytes = await reading;
  const control = globalThis[engine.app];
  await fitEngine(control, ext, leafen.context);
  const read = await fonts;
  await addFonts(control, read?.first ?? []);
  moreFonts = () => void read?.more(control).catch(() => undefined);
  openFile(engine, canvas, name, (await readied) ?? bytes.slice(0));
  await Promise.race([opened(control, name), broke]);
  // A change the engine tells of before it saves the file untouched makes that save no untouched one.
  const handed = new Promise((resolve) => {
    untouched = resolve;
    setTimeout(() => resolve(null), UNTOUCHED_WAIT_MS);
  });
  await control.execute("file.save").catch(() => undefined);
  const seen = await handed;
  untouched = null;
  if (seen && !changed) parts.seen(new Uint8Array(seen));
  return { control, saving, name: () => name };
}
