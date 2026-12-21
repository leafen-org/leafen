// An editor's page: the original's head — the file's kind, name, save state and Share — over the engine, which opens
// the file through the drive's WOPI host. The person holds the file's lock while they edit, so one person edits at a
// time; another reads it. Every save is the file's new version, with what the engine doesn't write back kept as the
// file had it (engine.ts `keep`). Where a save would still lose something — formatting on part of a cell's text in a
// cell the person changed, which the spreadsheet engine can't keep — it asks first, as the documents' Office Editor
// does: the changes go in a copy beside the file (and the editor goes on with the copy), over the file, whose version
// before stays in its history, or aren't saved. Where it isn't edited — the person may only read, or someone else is
// editing, or the browser can't draw the engines — the file shows in the package's light view to read.
import { useCallback, useEffect, useRef, useState } from "react";
import { holdFile, type Held } from "./hold";
import { watchIdle, watchRelease, type Holder } from "./presence";
import type { Session } from "@leafen/shared-web/authWire.generated";
import { engineCanDraw, openInEngine, type EngineControl, type Kept, type Kind, type LostCell, type Saved } from "./engine";
import { t, type MessageKey } from "./i18n";
import { readSeenOnceMade } from "./seen";
import { askForAccess, host, LockedElsewhere, NewerVersion, NotOpened, onPhone, openedCopy, whyNotEdited, type Content, type DriveFacts } from "./wopi";
import { download, renamedAfter } from "./download";
import { AskKeeping, Introduction, Released, StageSaid, UnsavedAtIdle, useIntroduction, type Keeping } from "./EditorDialogs";
import { copyName } from "./copyName";
import { useDefaultTemplate } from "./DefaultTemplate";
import { EditorHead } from "./EditorHead";
import { useFileFate } from "./fileFate";
import { useKeptKeys } from "./useKeptKeys";
import { editorAddress, engineOf, homeOf, type HomeKind } from "./kinds";
import { useMenus } from "./menus/useMenus";
import { useReadingMenus } from "./menus/reading";
import { useDeckModes } from "./deckModes";
import { useReadingPrint } from "./readingPrint";
import { useFilePage } from "./useFilePage";
import { CitationsPanel } from "./CitationsPanel";
import { CommentsPanel } from "./CommentsPanel";
import { DrivePane, type DrivePaneKind } from "./DrivePane";
import { AlternatingPanel } from "./AlternatingPanel";
import type { Leaving } from "./AccountMenu";
import { keepSaves, watchHands, watchSaveKeys } from "./saves";
import { useSaveState } from "./saveFailure";
import { keepEntered } from "./enteredCells";
import { Band } from "./Band";
import { keepPages, pagesIfWanted } from "./pages";
import { makeComparison } from "./compare";
import { keepChecklists } from "./menus/checklist";
import { keepPictures, type Pictures } from "./pictures";
import { lockName } from "./lockName";
import { readTheme } from "./menus/fileTheme";
import { appearanceRead } from "./appearance";
import { watchCardDraft } from "./drafts";
import { reachFile } from "./offline";
import { usePrinting } from "./printing";
import { showWhole, watchWhole } from "./engineWhole";
import { keepApart, openAgain, openApart, openedAgain } from "./reopen";
import { SignedOut, signInAgain } from "./SignedOut";
import { askForSignatures } from "./signing";
import { VersionHistory, type Reading } from "./VersionHistory";
import { Said, saidOf } from "./refusals";
import { useComing } from "./coming";
import { begunOpening, firstLook, looksAt, readyToLook, shownFirst, type Looked } from "./firstLook";

type Phase =
  | { kind: "loading" }
  | { kind: "editing" }
  | { kind: "reading" }
  | { kind: "message"; key: MessageKey; values?: Record<string, string> };

export function Editor({ fileId: opened, session, language }: { fileId: string; session: Session; language: string }) {
  // The file being edited: the one opened, or the copy a save went into.
  const [fileId, setFileId] = useState(opened);
  const canvas = useRef<HTMLCanvasElement>(null);
  const stage = useRef<HTMLDivElement>(null);
  // The engine's own title bar (its home, save, name, undo) is cut away, the
  // page's head standing for it; shown whole while a slideshow plays, its File
  // screen shows or one of its own windows is up (engineWhole.ts).
  const [cropped, setCropped] = useState(true);
  // The engine once the file may be changed in it, which the menu bar and the toolbar run.
  const [control, setControl] = useState<EngineControl | null>(null);
  const ran = useRef<() => void>(() => undefined);
  const printing = usePrinting();
  const [naming, setNaming] = useState(false);
  const present = useRef<(from?: import("./SlideshowButton").Started, inWindow?: boolean) => void>(() => undefined);
  const askToSign = useRef<(() => Promise<void>) | null>(null);
  const [reading, sheets] = [useRef<HTMLElement>(null), useRef<HTMLElement>(null)];
  const [phase, setPhase] = useState<Phase>({ kind: "loading" });
  const [name, setName] = useState("");
  const [kind, setKind] = useState<Kind | null>(null);
  const { state, failing, told } = useSaveState();
  // What is saved is on this device, the drive not reached (offline.ts).
  const [away, setAway] = useState(false);
  const [banner, setBanner] = useState<MessageKey | null>(null);
  const [facts, setFacts] = useState<DriveFacts | null>(null);
  // The first time a person opens an Office file, on any of their devices, the
  // editors introduce themselves, as the original introduces its Office editing.
  const [intro, setIntro] = useIntroduction();
  // Who holds the file while it is read here, then whether they let it go;
  // and whether this editor let it go after sitting untouched.
  const [holder, setHolder] = useState<Holder | null | undefined>(undefined);
  const [free, setFree] = useState(false);
  const [released, setReleased] = useState(false);
  // Left untouched with changes it couldn't save: the file kept, and a way to save again.
  const [unsavedAtIdle, setUnsavedAtIdle] = useState(false);
  const saveAgain = useRef<() => void>(() => undefined);
  // The sign-in it was opened with ended with something unsaved here, and what the last save that failed had.
  const [out, setOut] = useState(false);
  const [unsent, setUnsent] = useState<{ bytes: Uint8Array; name: string } | null>(null);
  // Whether what was changed here before someone else took the file was put in a copy.
  const [keptApart, setKeptApart] = useState(false);
  const takeHere = useRef<() => Promise<boolean>>(async () => false);
  // Gives the drive the open file's pages where it wants them (pages.ts): its readers may have been kept from the file itself just now.
  const wantedPages = useRef<() => void>(() => undefined);
  const [commenting, setCommenting] = useState(false);
  // The citations side sheet (CitationsPanel.tsx), where the comments aren't.
  const [citing, setCiting] = useState(false);
  const [alternating, setAlternating] = useState(false);
  // One of the drive's panes for the file beside it (DrivePane.tsx).
  const [pane, setPane] = useState<DrivePaneKind | null>(null);
  // The editor's version history over the page, the versions drawn as the file is read, and a version restored.
  const [versions, setVersions] = useState(false);
  const [readingAs, setReadingAs] = useState<Reading | null>(null);
  const restore = useRef<((version: string) => Promise<void>) | null>(null);
  // What the drive has of the file that the editor holds too: the next save, or a version read, is sent as its difference from it.
  const latest = useRef<Content | null>(null);
  // What is saved and let go of before the person signs out (AccountMenu.tsx); null where nothing is edited.
  const leaving = useRef<Leaving | null>(null);
  // A save that would lose something, waiting for the person's answer.
  const [asking, setAsking] = useState<{ lost: LostCell[]; answer: (how: Keeping) => void } | null>(null);
  // While the engine opens the file nothing is written in it: it is covered,
  // then seen, and touched only once the engine has saved it untouched (engine.ts).
  const [opening, setOpening] = useState<"covered" | "under" | "seen" | null>("covered");
  const coming = useComing();
  const [looked, setLooked] = useState<Looked>(null);
  const untouchable = phase.kind === "editing" && opening !== null;
  const { holding, lightShown } = shownFirst(looked, phase.kind, untouchable, opening);
  const keys = useKeptKeys(stage, holding, coming.held, session.user.id, opened);
  // The screen's language as a file opens: a language read later (the account's, as the tab comes
  // back) redraws the screen's own words at once, and the open file takes it at its next opening —
  // it isn't closed and opened again, which would lose its undo and what is on its way to be saved.
  const languageAtOpen = useRef(language);
  languageAtOpen.current = language;
  useEffect(() => {
    const language = languageAtOpen.current;
    let live = true;
    let release: () => void = () => undefined;
    let stopWatch: () => void = () => undefined;
    let stopIdle: () => void = () => undefined;
    let stopShown: () => void = () => undefined;
    let stopSaves: () => void = () => undefined;
    let stopReach: () => void = () => undefined;
    let letEdit: () => void = () => undefined;
    (async () => {
      const [base, known, openIt] = await begunOpening(opened, false);
      if (!base) return live && setPhase({ kind: "message", key: "editor.noEngine" });
      if (!live) return;
      const of = (name: string) => {
        setName(name);
        document.title = `${name} — ${t("app.name")}`;
        setFacts(known);
        const engineKind = engineOf(known.mimeType, name);
        setKind(engineKind);
        return engineKind;
      };
      // One to be seen and not taken is never handed to the page: its pages are the server's pictures (seen.ts).
      if (known.capabilities?.canDownload === false) {
        of(known.name ?? "");
        setPhase({ kind: "reading" });
        if (reading.current) await readSeenOnceMade(opened, reading.current, sheets.current, () => live, (waits) => setBanner(waits ? "refused.previewPending" : null));
        return;
      }
      // What draws the file to read first comes while the file is opened, and the engine, compiled, where the person may edit it.
      const mayEdit = known.capabilities?.canEdit !== false && !onPhone();
      readyToLook(base, engineOf(known.mimeType, known.name ?? ""), mayEdit, coming.engine);
      const lookAt = looksAt((kind, named, bytes, editor) => (setLooked(editor ? "edit" : "read"),
        firstLook(base, kind, bytes, named, language, () => reading.current, () => sheets.current, editor, () => keys.current)),
      { user: mayEdit ? session.user.id : "", fileId: opened, kind: () => (live ? of(known.name ?? "") : null), name: known.name ?? "" });
      const { opened: editing, file, here } = await openIt();
      // The file's bytes come while its information is asked (what the drive keeps of it was read as the opening began, known): it is read whether it is edited here or only seen.
      const content = file.content();
      void content.catch(() => undefined);
      const info = await file.info();
      if (!live) return;
      const engineKind = of(info.BaseFileName);
      if (!engineKind) return setPhase({ kind: "message", key: "editor.unsupported" });
      setReadingAs({ kind: engineKind, base });
      // The engine reads the format from the name: one without its ending is given it.
      const engineName = info.BaseFileName.toLowerCase().endsWith(`.${engineKind}`) ? info.BaseFileName : `${info.BaseFileName}.${engineKind}`;
      // Drawn to read the moment it comes, whether it is read or edited here: what an editor waits for comes meanwhile.
      const look = lookAt(engineKind, engineName, async () => (await content).bytes, editing.canWrite && info.UserCanWrite && !onPhone());
      const read = async (why: MessageKey | null) => {
        latest.current = await content;
        if (!live) return;
        setBanner(why);
        setPhase({ kind: "reading" });
        look.back();
        await look.draw();
      };
      // One who only reads reads whatever the browser: the browser is the reason only for one who may edit.
      if (!editing.canWrite || !info.UserCanWrite) return read(whyNotEdited(known));
      if (!(await engineCanDraw(base))) return read("editor.cantDraw");
      if (onPhone()) return read("editor.onPhone");
      const lock = await lockName(opened, new Promise((done) => (letEdit = done)));
      const locked = await file.lock(lock);
      // An opening left meanwhile (another file, signed out) lets go of what it took.
      if (!live) {
        letEdit();
        if (locked) void file.unlock(lock);
        return;
      }
      if (!locked) {
        letEdit();
        takeHere.current = file.letGo;
        setKeptApart(openedAgain(opened) === "editor.keptApart");
        setHolder(editing.editing);
        stopWatch = watchRelease(opened, () => live && setFree(true), (now) => live && setHolder(now));
        return read("editor.lockedElsewhere");
      }
      // Held while edited (hold.ts): renewed, taken back after a sleep, its ticket renewed.
      const held: Held = holdFile(opened, editing, file, lock, {
        lost: () => changedUnder("taken"),
        seen: () => latest.current?.version ?? "",
        newer: () => changedUnder("newer"),
        signedOut: signInAgain(() => saves, (now) => live && setOut(now)),
      });
      // The file edited here: the opened one, the copy it goes on with, or what one made on this device became.
      let fileNow = opened;
      const reach = reachFile({
        user: session.user.id, fileId: () => fileNow, held, lock, here, away: (now) => live && setAway(now),
        again: () => (saves.changed(), void saves.settle()),
        changed: () => void reopen("newer", null),
        became: (id, version) => {
          fileNow = id;
          if (latest.current) latest.current = { ...latest.current, version, changed: true };
          window.history.replaceState(window.history.state, "", `${editorAddress(homeOf(known.mimeType) ?? "document", id)}${window.location.search}`);
          if (live) setFileId(id);
        },
      });
      stopReach = reach.stop;
      // Let go of as the page is left, and taken back as it is shown again, by the holding itself (hold.ts).
      release = () => held.stop(true);
      const { bytes } = (latest.current = await content);
      if (!live || !canvas.current) return;
      setPhase({ kind: "editing" });
      const again = openedAgain(opened);
      if (again) setBanner(again);
      let current = info.BaseFileName; // The opened file's name, or the copy's.
      // What the engine doesn't write back, kept (engine.ts): until the engine has started, as it hands over.
      let keep = async (handed: Uint8Array): Promise<Kept> => ({ bytes: handed, lost: [], judged: false });
      // The cells asked about whose save went through: asked about again only
      // when another cell formatted in part is changed.
      const answered = new Set<string>();
      const named = ({ sheet, ref, was }: LostCell) => was ?? `${sheet}!${ref}`;
      // Whether the person was asked about a save that couldn't be judged, and it went through.
      let unjudged = false;
      let askEngine: (byItself?: boolean) => Promise<unknown> = async () => undefined;
      let pictures: Pictures | null = null;
      let handFonts: () => Promise<void> = async () => undefined;
      // Not while a cell is typed in, nor a letter put together in one (Korean, Japanese, Chinese), which a save would end.
      // A document's or a deck's save leaves such a letter be and has all before it: whoever stops to think has the last
      // one still being put together, and would have nothing saved for as long as they do.
      let typingCell = false;
      let composing = false;
      const mayByItself = () => !typingCell && !(composing && engineKind === "xlsx") && !printing.trying();
      const entered = engineKind === "xlsx" ? keepEntered(session.user.id, () => fileNow, latest, printing.trying) : undefined;
      const saves = keepSaves((byItself) => askEngine(byItself), (now, why) => live && told(now, why), mayByItself, entered, latest.current.changed && !here);
      // A change the engine says nothing of — a comment's words written in its card, say — is found by asking it,
      // a moment after a hand was last on the page, whether its file has changed since it was saved.
      let askChanged: () => Promise<boolean> = async () => false;
      // Whether a cell is open, whose letters the workbook hasn't yet and saving enters.
      let askWriting: () => Promise<boolean> = async () => false;
      let lookLater = 0;
      const handled = () => {
        if (printing.trying()) return;
        saves.touched();
        window.clearTimeout(lookLater);
        lookLater = window.setTimeout(() => void askChanged().then((changed) => changed && live && !printing.trying() && saves.changed(), () => undefined), 1500);
      };
      const unwatch = watchHands(handled, (now) => (composing = now));
      const unwatchKeys = watchSaveKeys(async () => {
        if (!printing.trying() && (saves.now() !== "saved" || (await askChanged()) || (await askWriting()))) await askEngine();
      });
      stopSaves = () => {
        unwatchKeys();
        window.clearTimeout(lookLater);
        saves.stop();
        entered?.stop();
        void pictures?.stop();
        unwatch();
      };
      const ask = (lost: LostCell[]) => new Promise<Keeping>((answer) => setAsking({ lost, answer }));
      // Goes on with a copy saved beside the file: its lock taken, the file's let go; false where it can't be.
      const goOnWith = async (copy: Awaited<ReturnType<typeof file.saveCopy>>) => {
        const reached = openedCopy(copy, editing);
        const next = host(reached);
        if (!(await next.lock(lock).catch(() => false))) return false;
        void held.file().unlock(lock);
        held.switchTo(next, reached);
        current = copy.Name;
        const id = /\/files\/([^/?]+)/u.exec(copy.Url)?.[1] ?? "";
        fileNow = id;
        if (copy.HostEditUrl) window.history.replaceState(window.history.state, "", `${copy.HostEditUrl}${window.location.search}`);
        if (live) {
          setFileId(id);
          setName(copy.Name);
          document.title = `${copy.Name} — ${t("app.name")}`;
          setBanner("keep.savedAsCopy");
        }
        return true;
      };
      // The file changed under the editor — another version put in the drive
      // outside it, or someone else editing it now: it is opened again as it
      // is, what was changed here and isn't in it kept apart.
      const reopen = async (why: "newer" | "taken", changed: Uint8Array | null) => {
        const copy = changed && (await keepApart(held.file(), changed, current, known.mimeType, session.user.id));
        if (copy) await Promise.all([reach.copied(), entered?.letGo()]);
        await letGo();
        if (copy && reach.apart()) return openApart(homeOf(known.mimeType) ?? "document", copy);
        openAgain(fileNow, changed ? `${why}Copied` : why);
      };
      const changedUnder = (why: "newer" | "taken") => void (saves.now() === "saved" ? reopen(why, null) : saves.settle());
      const letGo = async () => {
        saves.stop();
        reach.stop();
        await pictures?.stop();
        await held.stop(true);
      };
      const save = (saved: Saved) => {
        if (!saved.bytes) return;
        const handed = String(saved.name ?? "");
        const handedKind = /\.([a-z0-9]+)$/iu.exec(handed)?.[1]?.toLowerCase();
        // Another document in the engine — a new one, or this one under
        // another name — isn't saved over the page's file.
        if (handedKind === engineKind && !saved.export && handed.toLowerCase() !== engineName.toLowerCase()) return setBanner("editor.openElsewhere");
        // An export, or a copy in another format, is the person's to keep: it downloads.
        if (handedKind !== engineKind || saved.export) return download(new Uint8Array(saved.bytes), renamedAfter(current, handed.split(/[\\/]/u).pop() || engineName));
        const bytes = new Uint8Array(saved.bytes);
        // One save at a time, in the order the engine handed them over.
        void saves.handed(async (byItself, here) => {
          const kept = await keep(bytes);
          if (here) return reach.keep(kept.bytes, { from: latest.current, byItself });
          let how: Keeping = "original";
          const fresh = kept.lost.filter((cell) => !answered.has(named(cell)));
          if (fresh.length || (!kept.judged && !unjudged)) {
            how = await ask(fresh);
            if (live) setAsking(null);
            if (how === "cancel") return false;
          }
          try {
            if (how === "copy") {
              const copy = await held.under((at) => at.saveCopy(kept.bytes, copyName(current)));
              // The copy has the changes; the file, still the one edited here, is left as it was.
              if (!(await goOnWith(copy))) {
                setBanner("keep.copyNotOpened");
                return false;
              }
              latest.current = null;
            } else {
              latest.current = await reach.save(kept.bytes, { from: latest.current, byItself });
            }
          } catch (error: unknown) {
            if (live) setUnsent({ bytes: kept.bytes, name: current });
            if (!(error instanceof NewerVersion || error instanceof LockedElsewhere)) throw error;
            await reopen(error instanceof NewerVersion ? "newer" : "taken", kept.bytes);
            return true;
          }
          pictures?.saved();
          void handFonts();
          for (const cell of kept.lost) answered.add(named(cell));
          if (!kept.judged) unjudged = true;
          return true;
        });
      };
      // The engines read the screen's language and theme from the page's address as they start.
      await appearanceRead();
      const theme = document.documentElement.dataset.theme ?? "light";
      window.history.replaceState(window.history.state, "", `${window.location.pathname}?${new URLSearchParams({ lang: language, theme })}`);
      try {
        void readTheme(engineKind, bytes);
        const engine = await openInEngine(base, engineKind, canvas.current, engineName, bytes,
          { locale: language, theme, author: info.UserFriendlyName || session.user.name },
          {
            save,
            dirty: (dirty) => dirty && !printing.trying() && saves.changed(),
            typing: (typing) => {
              typingCell = typing;
              if (typing) saves.changed();
              else saves.free();
            },
            another: () => setBanner("editor.newElsewhere"),
            opened: () => live && look.takeOver(() => live, setOpening),
            engine: (come, there) => live && coming.engine(come, there),
            fonts: (come, there) => live && coming.fonts(come, there),
            fontsMissing: () => live && setBanner("editor.fontsMissing"),
            fontsLate: () => live && setBanner("editor.fontsLate"),
            fontsCame: () => live && setBanner((said) => (said === "editor.fontsLate" ? null : said)),
          });
        if ((await look.over(), live)) (await look.handOver(engine.control, canvas.current), setOpening(null), coming.editable());
        keep = engine.keep;
        askEngine = async (byItself = false) => {
          await printing.takeBack();
          return engine.save(byItself);
        };
        printing.of({
          pdf: engine.pdf,
          made: engine.made,
          take: async () => {
            if (saves.now() === "saved" && ((await askChanged()) || (await askWriting()))) saves.changed();
            await saves.takeNow().then(() => entered?.now());
          },
          settled: () => (entered?.settled(), void askChanged().then((changed) => changed && live && saves.changed(), () => undefined)),
        });
        handFonts = engine.fonts;
        ran.current = () => (engine.ran(), void engine.fonts());
        // The spreadsheet says so in its inspection, the others in their file's facts.
        askChanged = async () => Boolean(((await engine.control.execute(engineKind === "xlsx" ? "document.inspect" : "file.info")) as { dirty?: boolean } | undefined)?.dirty);
        if (engineKind === "xlsx") askWriting = async () => Boolean(((await engine.control.uiInspect()) as { editor?: unknown } | null)?.editor);
        await entered?.watch(engine.control);
        if (live) setControl(() => engine.control);
        const letCards = engineKind === "docx" ? watchCardDraft(engine.control) : () => undefined;
        // A slideshow started from the head ends its full screen with the show, and takes the keys at once.
        const whole = watchWhole(engine.control, () => stage.current, (now) => live && setCropped(now));
        stopShown = () => (whole(), letCards());
        present.current = (from = "shown", inWindow = false) => {
          setCropped(false);
          showWhole(inWindow ? null : stage.current, () => (canvas.current?.focus({ preventScroll: true }), engine.control.execute(from === "start" ? "show.fromStart" : "show.fromCurrent").catch(() => undefined)));
        };
        askToSign.current = () => askForSignatures(fileNow, saves.finish, engine.pdf);
        pictures = keepPictures(() => fileNow, async () => engine.picture(latest.current?.bytes ?? bytes), keepPages(() => fileNow, () => engine.pages(latest.current?.bytes ?? bytes)));
        if (!known.hasThumbnail) pictures.saved();
        // Opened by one who may edit it, a file its readers may only see has its pages made at once where the drive
        // asks for them, not only once it is changed: its readers see it without waiting for a change.
        wantedPages.current = () => void pagesIfWanted(fileNow, () => engine.pages(latest.current?.bytes ?? bytes)).catch(() => undefined);
        wantedPages.current();
        // A comparison the person asked for, opened for the first time, has the differences it was made for marked (compare.ts).
        if (engineKind === "docx") void makeComparison(fileNow, session.user.id, engine.control, saves).catch(() => live && setBanner("compare.unread"));
        // A document's checklists kept as the original's while it is edited (menus/checklist.ts).
        if (engineKind === "docx") {
          const stopLists = keepChecklists(engine.control, () => stage.current);
          const stopBefore = stopSaves;
          stopSaves = () => (stopBefore(), stopLists());
        }
        saveAgain.current = () => void saves.settle();
        leaving.current = { settle: saves.settle, finish: saves.finish, letGo };
        if (latest.current?.changed && !here) saves.changed(); // What a page of it left here, not in the drive yet (leftSaves.ts).
        // A version restored is the file's newest again under the lock — what is unsaved saved first, as its own
        // version, or nothing is restored — and the editor opens the file again.
        restore.current = async (version: string) => {
          const of = fileNow;
          if (!(await saves.finish())) throw new Said(t("versions.unsaved"));
          // The save went in a copy: the copy is what is edited now, and the file was left as it was.
          if (fileNow !== of) throw new Said(t("versions.nowCopy"));
          await held.under((at) => at.restoreVersion(lock, version));
          await letGo();
          openAgain(fileNow, "restored");
        };
        // Left untouched, the editor saves what is unsaved and lets the file go — only once it is saved: a save that
        // fails keeps the file held and the changes in the editor, and says so.
        const idle = async () => {
          if (saves.now() !== "saved") {
            await held.retake();
            await saves.settle();
          }
          if (!live) return;
          if (saves.now() !== "saved") {
            setUnsavedAtIdle(true);
            stopIdle = watchIdle(idle);
            return;
          }
          saves.stop();
          reach.stop();
          letEdit();
          release();
          release = () => undefined;
          leaving.current = null;
          setReleased(true);
        };
        stopIdle = watchIdle(idle);
      } catch {
        // The engine didn't start or open the file: it is read instead, and
        // left for someone else to edit.
        stopSaves();
        release();
        release = () => undefined;
        coming.failed();
        return read("editor.engineFailed");
      }
    })().catch((error: unknown) => {
      if (!live) return;
      if (error instanceof NotOpened && error.status === 404) return askForAccess(fileId);
      setPhase(
        // Turned off by the organization, the drive is too: no way to it is offered.
        error instanceof NotOpened && error.reason === "domainPolicy" ? { kind: "message", key: "home.off" }
        : { kind: "message", key: "editor.failed", values: { message: saidOf(error) } });
    });
    return () => {
      live = false;
      stopWatch();
      stopIdle();
      stopShown();
      stopSaves();
      stopReach();
      letEdit();
      release();
    };
  }, [opened, session.user.id, session.user.name, printing, told]);
  const held = useCallback(() => (latest.current?.changed ? null : latest.current), []);
  const toLeave = useCallback(() => leaving.current, []);
  const settle = useCallback(() => leaving.current?.finish() ?? Promise.resolve(true), []);
  const letGo = useCallback(() => leaving.current?.letGo() ?? Promise.resolve(), []);
  const named = useCallback((next: string) => {
    setName(next);
    document.title = `${next} — ${t("app.name")}`;
  }, []);
  const fate = useFileFate({ user: session.user.id, fileId, name, facts, phase: phase.kind, released, state, unsent, leaving: toLeave, onNamed: named, pagesWanted: wantedPages });
  const template = useDefaultTemplate({ control: released ? null : control, presentation: kind === "pptx", createdTime: facts?.createdTime, language });
  const closePane = useCallback(() => setPane(null), []);
  const signNow = useCallback(() => askToSign.current?.() ?? Promise.resolve(), []);
  const shared = useCallback(() => wantedPages.current(), []);
  const { page, over } = useFilePage({
    fileId, name, home: facts ? homeOf(facts.mimeType) : null, facts, session, language, settle, letGo, download,
    onRename: useCallback(() => setNaming(true), []), onVersions: useCallback(() => setVersions(true), []), onComment: useCallback(() => (setPane(null), setCommenting(true)), []),
    onShared: shared,
    onPane: useCallback((which: DrivePaneKind) => (setCommenting(false), setPane(which)), []),
    onPresent: useCallback(() => present.current(), []), onFullScreen: useCallback(() => void stage.current?.requestFullscreen?.().catch(() => undefined), []), onTemplates: template.open,
    onSign: kind === "docx" && phase.kind === "editing" && !released ? signNow : undefined,
    onCitations: useCallback(() => (setCommenting(false), setPane(null), setCiting(true)), []),
    onAlternating: useCallback(() => (setCommenting(false), setPane(null), setAlternating(true)), []),
  });
  const bytes = useCallback(() => latest.current?.bytes ?? null, []);
  const modes = useDeckModes({ on: kind === "pptx" && phase.kind === "editing" && !released && control !== null, control, settle, bytes, base: readingAs?.base ?? null, name, language,
    reading, sheets, canvas, page });
  const readingPrint = useReadingPrint({ kind, fileId, name, language, bytes });
  const reads = useReadingMenus({ kind, page: modes.page, reading: phase.kind === "reading" || modes.shown, taken: facts?.capabilities?.canDownload !== false,
    editor: Boolean(facts?.capabilities?.canEdit), prints: readingPrint, base: readingAs?.base ?? null, mode: modes.shown ? modes.mode : "editing" });
  const menus = useMenus({ control: released || modes.shown ? null : control, kind, page: modes.page, stem: name, download,
    pdf: printing.pdf, made: printing.made, hold: printing.hold, bytes, ran: useCallback(() => ran.current(), []), waiting: looked === "edit" && phase.kind !== "reading" && phase.kind !== "message" && !modes.shown });
  const marks: Record<Kind, string> = { docx: "W", xlsx: "X", pptx: "P" }, homes: Record<Kind, HomeKind> = { docx: "document", xlsx: "spreadsheets", pptx: "presentation" };
  return (
    <div className="office">
      {fate}
      <EditorHead
        fileId={fileId}
        name={name}
        format={kind ? { mark: marks[kind], kindClass: `kind-${kind}`, ext: kind, home: homes[kind] } : null}
        facts={facts}
        state={phase.kind === "editing" ? (away && state === "saved" ? "away" : state) : phase.kind === "reading" ? "saved" : null}
        failing={failing} session={session}
        leaving={toLeave}
        menus={cropped && (menus.bar ?? reads.bar)}
        naming={naming}
        onNaming={setNaming}
        onNamed={named}
        onDetails={page.details}
        onComments={modes.mode === "viewing" ? undefined : () => (setPane(null), setCommenting(!commenting))}
        onPresent={kind !== "pptx" ? undefined : phase.kind === "editing" && !modes.shown ? (at, inWindow) => present.current(at, inWindow) : phase.kind === "reading" || modes.shown ? reads.present : undefined}
        presenter={phase.kind === "editing" && !modes.shown}
        onVersions={() => setVersions(true)}
        onShared={shared}
        coming={coming.mark}
      />
      {versions && (
        <VersionHistory fileId={fileId} name={name} parent={facts?.parents?.[0]} reading={readingAs} held={held} language={language}
          canRestore={phase.kind === "editing" && !released && restore.current !== null}
          onRestore={(version) => restore.current ? restore.current(version) : Promise.reject(new Said(t("versions.cantRestore")))}
          onClose={() => setVersions(false)} />
      )}
      <div>
      {cropped && (menus.tools ?? reads.tools)}
      <Band fileId={fileId} failing={released ? null : failing} free={free} banner={banner} holder={holder} keptApart={keptApart} onHere={() => takeHere.current()} onClose={() => setBanner(null)} />
      </div>
      {unsavedAtIdle && <UnsavedAtIdle onKeep={() => setUnsavedAtIdle(false)} onSave={() => (setUnsavedAtIdle(false), saveAgain.current())} />}
      {released && <Released />}
      {out && <SignedOut email={session.user.email} onDownload={unsent ? () => download(unsent.bytes, unsent.name) : undefined} />}
      {asking && <AskKeeping lost={asking.lost} answer={asking.answer} />}
      {intro && phase.kind === "editing" && <Introduction onClose={() => setIntro(false)} />}
      {over}{modes.toast}
      {menus.over}
      {readingPrint.over}
      <div className={`office-body${commenting || pane || ((citing || alternating || menus.panel) && control && !released) || template.panel || reads.panel ? " with-comments" : ""}`}>
      <div className="office-stage" ref={stage}>
        <StageSaid fileId={fileId} said={phase.kind === "message" ? phase : null} loading={phase.kind === "loading" && !looked} />
        {untouchable && (
          <div className={`office-opening ${opening}${lightShown ? " looked" : ""}`}>
            {opening === "covered" && !lightShown && <div className="office-message">{t("app.loading")}</div>}
          </div>
        )}
        <canvas ref={canvas} hidden={phase.kind !== "editing"}
          className={`${cropped ? `crop${menus.bar || modes.shown ? " menus" : ""} ${kind}` : ""}${modes.shown ? " behind" : !lightShown ? "" : opening === "under" ? " under" : " behind"}`} />
        <main className="light" ref={reading} hidden={!lightShown && !modes.shown} />
        <nav className="sheets" ref={sheets} hidden />
      </div>
      {commenting ? <CommentsPanel fileId={fileId} mayComment={facts?.capabilities?.canComment !== false} onClose={() => setCommenting(false)} />
        : pane ? <DrivePane key={pane} fileId={fileId} which={pane} onClose={closePane} />
        : citing && control && !released ? <CitationsPanel control={control} onClose={() => setCiting(false)} />
        : alternating && control && !released ? <AlternatingPanel control={control} onClose={() => setAlternating(false)} /> : menus.panel && !released ? menus.panel : template.panel || reads.panel}
      </div>
    </div>
  );
}
