// A Hangul file's editor's page, /office/hwp/d/<file>/edit: the same head as
// the other editors' over rhwp's studio, which opens the file through the
// drive's WOPI host under the person's lock. A save writes the file back in
// its own format — an HWP that rhwp can't write back whole as HWPX, the file
// renamed so and the person told — as the file's new version. Where it isn't
// edited, rhwp draws its pages to read.
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { holdFile, type Held } from "./hold";
import { watchHolder, watchIdle, type Holder } from "./presence";
import type { Session } from "@leafen/shared-web/authWire.generated";
import { hasLine } from "@leafen/shared-web/filesComing";
import { hangulShut } from "@leafen/shared-web/hangulShut";
import { DrivePane, type DrivePaneKind } from "./DrivePane";
import { Released, UnsavedAtIdle } from "./EditorDialogs";
import { EditorHead } from "./EditorHead";
import { useFileFate } from "./fileFate";
import { CommentsPanel } from "./CommentsPanel";
import type { Leaving } from "./AccountMenu";
import { keepSaves, watchSaveKeys } from "./saves";
import { useSaveState } from "./saveFailure";
import { useFileStands } from "./fileStands";
import { Band } from "./Band";
import { keepPages, pagesIfWanted, pagesOfHangul } from "./pages";
import { drawPages, hangulFile } from "./read";
import { keepPictures, noPictures, pictureOfPage } from "./pictures";
import { download, renamedAfter } from "./download";
import { editorAddress } from "./kinds";
import { leftHere, same } from "./leftSaves";
import { lockName } from "./lockName";
import { reachFile } from "./offline";
import { keepApart, openAgain, openApart, openedAgain } from "./reopen";
import { VersionHistory, type Reading } from "./VersionHistory";
import { isHwpx, openStudio, printPages, readPages, savedBytes, tellPassword, type Studio } from "./hangul";
import { askFor, type Asked } from "./sealed";
import { t, type MessageKey } from "./i18n";
import { HangulStage, type Phase } from "./HangulStage";
import { waitsForPages } from "./Waiting";
import { standAsStudio } from "./hangulPlace";
import { pictured } from "./pictured";
import { keysToDocument } from "./keysBack";
import { readSeenOnceMade } from "./seen";
import { usePrintHeld } from "./printHeld";
import { SignedOut, signInAgain } from "./SignedOut";
import { askForAccess, driveFacts, editsFile, LockedElsewhere, NewerVersion, NotOpened, onPhone, whyNotEdited, type Content, type DriveFacts } from "./wopi";
import { Said, saidOf } from "./refusals";
import { useComing } from "./coming";
import { begunOpening } from "./firstLook";
import { studioTakes, watchPages } from "./hangulAhead";
import { useKeptKeys } from "./useKeptKeys";
import { heldReading, type HeldReading } from "./heldReading";
import { useFilePage } from "./useFilePage";
import { useHangulMenus } from "./menus/useHangulMenus";
import { useReadingMenus } from "./menus/reading";
import "./first-look.css";

export function HangulEditor({ fileId: first, session, language }: { fileId: string; session: Session; language: string }) {
  // The file being edited: the one opened, or what one made on this device became in the drive.
  const [fileId, setFileId] = useState(first);
  const stage = useRef<HTMLDivElement>(null);
  const pages = useRef<HTMLElement>(null);
  const [phase, setPhase] = useState<Phase>({ kind: "loading" });
  // Till the studio has the file, its pages are drawn to read by rhwp's core, which comes and starts sooner (firstLook.ts's
  // way), and how much of the studio has come is said in the head where that takes more than a moment (coming.tsx).
  // With the file in it, the studio is drawn under them first, and they go once it is ("under").
  const [opening, setOpening] = useState<boolean | "under">(true);
  const [looked, setLooked] = useState(false);
  const [asked, setAsked] = useState<Asked | null>(null);
  const coming = useComing();
  // Shown while the opening waits for what a page left here to go to the drive, too (leftSaves.ts).
  const holding = (phase.kind === "editing" && Boolean(opening)) || (phase.kind === "loading" && looked);
  // Pressed and typed on them meanwhile, it goes in there (hangulAhead.ts).
  const keys = useKeptKeys(stage, holding, coming.held, session.user.id, first);
  const [name, setName] = useState("");
  const [facts, setFacts] = useState<DriveFacts | null>(null);
  const { state, failing, told } = useSaveState();
  // What is saved is on this device, the drive not reached (offline.ts).
  const [away, setAway] = useState(false);
  const [banner, setBanner] = useState<MessageKey | null>(null);
  // Why the studio gave way to reading, kept on the page for whoever looks into it.
  const [failure, setFailure] = useState("");
  const [holder, setHolder] = useState<Holder | null | undefined>(undefined);
  const [free, setFree] = useState(false);
  const [released, setReleased] = useState(false);
  // Left untouched with changes it couldn't save: the file kept, and a way to save again.
  const [unsavedAtIdle, setUnsavedAtIdle] = useState(false);
  const saveAgain = useRef<() => void>(() => undefined);
  // Whether what was changed here before someone else took the file was put in a copy.
  const [keptApart, setKeptApart] = useState(false);
  const takeHere = useRef<() => Promise<boolean>>(async () => false);
  // Gives the drive the open file's pages where it wants them (pages.ts), asked again once the share window closes.
  const wantedPages = useRef<() => void>(() => undefined);
  const [naming, setNaming] = useState(false);
  // What stands beside the file, one at a time: its comments, or one of the drive's panes for it (DrivePane.tsx).
  const [beside, setBeside] = useState<"comments" | DrivePaneKind | null>(null);
  // The studio, once the file is open in it to be changed: the menus run its commands.
  const [studioOpen, setStudioOpen] = useState<Studio | null>(null);
  const named = useCallback((next: string) => {
    setName(next);
    document.title = `${next} — ${t("app.name")}`;
  }, []);
  // The editor's version history over the page, the versions drawn by rhwp, and a version restored.
  const [versions, setVersions] = useState(false);
  const [readingAs, setReadingAs] = useState<Reading | null>(null);
  // What whoever made the file holds back of it, saving it for distribution (heldReading.ts).
  const [kept, setKept] = useState<HeldReading | null>(null);
  // One that may not be taken is read only, its print keys printing nothing (printHeld.ts).
  usePrintHeld(phase.kind === "reading" && facts?.capabilities?.canDownload === false);
  const restore = useRef<((version: string) => Promise<void>) | null>(null);
  // What the drive has of the file that the editor holds too: the next save, or a version read, is sent as its difference from it.
  const latest = useRef<Content | null>(null);
  // What is saved and let go of before the person signs out (AccountMenu.tsx); null where nothing is edited.
  const leaving = useRef<Leaving | null>(null);
  // The sign-in it was opened with ended with something unsaved here, and what the last save that failed had.
  const [signedOut, setOut] = useState(false);
  const [unsent, setUnsent] = useState<{ bytes: Uint8Array; name: string } | null>(null);
  // The screen's language as a file opens: a language read later (the account's, as the tab comes
  // back) redraws the screen's own words at once, and the open file takes it at its next opening —
  // it isn't closed and opened again, which would lose its undo and what is on its way to be saved.
  const languageAtOpen = useRef(language);
  languageAtOpen.current = language;
  useEffect(() => {
    const language = languageAtOpen.current;
    let live = true;
    let watch = 0;
    let release: () => void = () => undefined;
    let heard: (event: MessageEvent) => void = () => undefined;
    let stopWatch: () => void = () => undefined;
    let stopIdle: () => void = () => undefined;
    let stopSaves: () => void = () => undefined;
    let stopReach: () => void = () => undefined;
    let letEdit: () => void = () => undefined;
    let unplace: () => void = () => undefined;
    let unwatchPages: () => void = () => undefined;
    (async () => {
      const [base, known, openIt] = await begunOpening(first, true);
      if (!base) return live && setPhase({ kind: "message", key: "editor.noHangul" });
      setReadingAs({ kind: "hwp", base });
      if (!live) return;
      // One to be seen and not taken is never handed to the page: its pages are the server's pictures (seen.ts).
      if (known.capabilities?.canDownload === false) {
        const named = known.name ?? "";
        setName(named);
        document.title = `${named} — ${t("app.name")}`;
        setFacts(known);
        setPhase({ kind: "reading" });
        if (pages.current) await readSeenOnceMade(first, pages.current, null, () => live, (waits) => setBanner(waits ? "refused.previewPending" : null));
        return;
      }
      let drawn: ReturnType<typeof readPages> | null = null;
      // Drawn where the studio will show them (hangulPlace.ts), and shown once there are pages: till then it says it opens.
      const stand = (at: HTMLElement) => {
        unplace();
        unwatchPages();
        unplace = standAsStudio(at);
        unwatchPages = watchPages(at, (place) => keys.current?.press(place));
      };
      // What a page of the person's left of it here, while that goes to the drive, which the opening waits for.
      const left = known.capabilities?.canEdit === false || onPhone() ? Promise.resolve(null) : leftHere(session.user.id, first).catch(() => null);
      let shownLeft: Uint8Array | null = null;
      let open = false;
      void left.then((bytes) => {
        if (!bytes || open || !live || !pages.current) return;
        shownLeft = bytes;
        named(known.name ?? "");
        setFacts(known);
        stand(pages.current);
        drawn = readPages(base, bytes, pages.current);
        void drawn.then(() => live && setLooked(true), () => undefined);
      });
      const { opened, file, here } = await openIt();
      open = true;
      // Its information; what the drive keeps of it was read as the opening began (known), not asked again.
      const info = await file.info();
      if (!live) return;
      let current = info.BaseFileName;
      setName(current);
      setFacts(known);
      document.title = `${current} — ${t("app.name")}`;
      latest.current = await file.content();
      const { bytes } = latest.current;
      // One a password keeps shut opens by it, asked for before anything is drawn or held (sealed.tsx).
      const shut = await hangulShut(bytes);
      if (shut === "distribution") throw new Said(t("sealed.distribution"));
      const unsealed = shut ? await askFor(base, bytes, (now) => live && setAsked(now)) : null;
      if (unsealed) drawn = null;
      // The file edited here: one made on this device becomes another in the drive.
      let fileNow = first;
      // The file as it is, where what was left here was drawn first and it is another.
      if (shownLeft && !same(shownLeft, bytes)) drawn = (await (drawn as ReturnType<typeof readPages> | null)?.catch(() => undefined), null);
      // Once, and anew after it failed: what failed for a file of the engine's that came broken is read again whole.
      const draw = () => {
        const drawing = (drawn ??= unsealed ? Promise.resolve(drawPages(unsealed.doc, pages.current!).all) : readPages(base, bytes, pages.current!));
        void drawing.catch(() => drawn === drawing && (drawn = null));
        return drawing;
      };
      const read = async (why: MessageKey | null) => {
        if (!live || !pages.current) return;
        setBanner(why);
        setPhase({ kind: "reading" });
        unplace();
        await draw();
      };
      // One saved for distribution is read by everyone: what an editor saves of it would hold nothing back.
      const distributed = await heldReading(base, bytes, file, known, language);
      if (distributed && live) {
        setKept(distributed);
        restore.current = distributed.restore;
        (wantedPages.current = distributed.givePages)();
        return read(openedAgain(first));
      }
      if (!opened.canWrite || !info.UserCanWrite) return read(whyNotEdited(known));
      if (onPhone()) return read("editor.onPhone");
      if (unsealed?.short) return read("sealed.short");
      const lock = await lockName(first, new Promise((done) => (letEdit = done)));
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
        setKeptApart(openedAgain(first) === "editor.keptApart");
        setHolder(opened.editing);
        stopWatch = watchHolder(first, (now) => (setFree(!now), now && setHolder(now)));
        return read("editor.lockedElsewhere");
      }
      // Held while edited (hold.ts): renewed, taken back after a sleep, its ticket renewed.
      const held: Held = holdFile(first, opened, file, lock, {
        lost: () => changedUnder("taken"),
        seen: () => latest.current?.version ?? "",
        newer: () => changedUnder("newer"),
        signedOut: signInAgain(() => saves, (now) => live && setOut(now)),
      });
      const reach = reachFile({
        user: session.user.id, fileId: () => fileNow, held, lock, here, away: (now) => live && setAway(now),
        again: () => (saves.changed(), void saves.settle()),
        changed: () => void reopen("newer", null),
        became: (id, version) => {
          fileNow = id;
          if (latest.current) latest.current = { ...latest.current, version, changed: true };
          window.history.replaceState(window.history.state, "", editorAddress("hwp", id));
          if (live) (setFileId(id), void driveFacts(id).then((facts) => live && setFacts(facts), () => undefined));
        },
      });
      stopReach = reach.stop;
      // Let go of as the page is left, and taken back as it is shown again, by the holding itself (hold.ts).
      release = () => held.stop(true);
      if (!live || !stage.current || !pages.current) return;
      setPhase({ kind: "editing" });
      // What a page of it left here goes to the drive once the studio has it: till then the head says it is on its way.
      if (latest.current.changed && !here) told("saving");
      if (!shownLeft) stand(pages.current);
      void draw().then(() => live && setLooked(true), () => undefined);
      const again = openedAgain(first);
      if (again) setBanner(again);
      let studio: Studio;
      // How many changes the studio counts in what is saved: as it opened the file, before what was typed meanwhile goes in.
      let savedAt: number | undefined;
      const changes = async () => (await studio.getDocumentState().catch(() => null))?.changeSeq;
      try {
        studio = await hasLine(openStudio(base, stage.current, language, (bytes) => live && coming.engine(bytes, 0)));
        // The page's bar and toolbar stand in for the studio's own, which go before anything is seen in it.
        await studio.chrome.set({ menu: false, toolbar: false, statusbar: false }).catch(() => undefined);
        tellPassword(studio, unsealed?.password ?? null);
        await studio.loadFile(bytes.slice().buffer, current);
        if (live) (setOpening("under"), await pictured(() => studio.pageCount()));
        savedAt = await changes();
        const frame = stage.current?.querySelector("iframe");
        if (live && frame && pages.current) await keys.current?.hand(studioTakes(frame, pages.current));
        unwatchPages();
        if (live) (setOpening(false), coming.editable(), setStudioOpen(studio));
      } catch (error) {
        // The studio didn't start or open the file: it is read instead, and left for someone else to edit.
        setFailure(saidOf(error));
        coming.failed();
        release();
        release = () => undefined;
        stage.current?.replaceChildren();
        return read("editor.engineFailed");
      }
      let hwpx = isHwpx(bytes);
      // Writes the file as the studio has it, after any save before it.
      const save = () =>
        saves.handed(async (byItself, here) => {
          savedAt = await changes();
          const { bytes: out, asHwpx } = await savedBytes(studio, hwpx, unsealed?.password);
          if (here) return reach.keep(out, { from: latest.current, byItself });
          try {
            latest.current = await reach.save(out, { from: latest.current, byItself });
          } catch (error) {
            if (live) setUnsent({ bytes: out, name: asHwpx ? current.replace(/\.hwp$/iu, ".hwpx") : current });
            if (!(error instanceof NewerVersion || error instanceof LockedElsewhere)) throw error;
            await reopen(error instanceof NewerVersion ? "newer" : "taken", out);
            return true;
          }
          pictures.saved();
          if (asHwpx) {
            // An HWP rhwp couldn't write back whole is HWPX now: the drive gave the file that form's name and type.
            hwpx = true;
            current = (await held.file().info().catch(() => null))?.BaseFileName ?? `${current.replace(/\.hwp$/iu, "")}.hwpx`;
            setName(current);
            document.title = `${current} — ${t("app.name")}`;
            if (!unsealed) await studio.notifySaved(current).catch(() => undefined);
            setBanner("editor.savedAsHwpx");
          }
          return true;
        });
      // Its first page, as the studio lays it out; none of one a password keeps shut, nor its pages, which those without it would see.
      const pictures = unsealed ? noPictures : keepPictures(() => fileNow, async () =>
        pictureOfPage(await studio.getPageSvg(0)), keepPages(() => fileNow, async () => pagesOfHangul(await hangulFile(base, await studio.exportHwpx()))));
      if (!known.hasThumbnail) pictures.saved();
      // Opened by one who may edit it, a file its readers may only see has its pages made at once where the drive asks.
      wantedPages.current = () => unsealed ? undefined : void pagesIfWanted(fileNow, async () => pagesOfHangul(await hangulFile(base, await studio.exportHwpx()))).catch(() => undefined);
      wantedPages.current();
      const saves = keepSaves(save, (now, why) => live && told(now, why));
      const letGo = async () => {
        saves.stop();
        reach.stop();
        await pictures.stop();
        await held.stop(true);
      };
      // The file changed under the editor — another version put in the drive
      // outside it, or someone else editing it now: it is opened again as it
      // is, what was changed here and isn't in it kept apart.
      const reopen = async (why: "newer" | "taken", changed: Uint8Array | null) => {
        const copy = changed && (await keepApart(held.file(), changed, current, known.mimeType, session.user.id));
        if (copy) await reach.copied();
        await letGo();
        if (copy && reach.apart()) return openApart("hwp", copy);
        openAgain(fileNow, changed ? `${why}Copied` : why);
      };
      const changedUnder = (why: "newer" | "taken") => void (saves.now() === "saved" ? reopen(why, null) : saves.settle());
      // The studio answers its own while it has the keys; this, the page's head and panes.
      const unwatchKeys = watchSaveKeys(async () => {
        if (saves.now() !== "saved" || (await changes()) !== savedAt) await save();
      });
      stopSaves = () => {
        unwatchKeys();
        saves.stop();
        void pictures.stop();
      };
      const look = async () => {
        const now = await changes();
        if (now !== undefined && now !== savedAt) saves.changed();
      };
      watch = window.setInterval(() => void look(), 700);
      // The studio's Save, its print and its downloads come to the page through its bridge.
      heard = (event: MessageEvent) => {
        if (event.source !== studio.element.contentWindow) return;
        const data = (event.data ?? {}) as { leafenStudio?: string; edit?: boolean; pages?: { svg: string; width: number; height: number }[]; title?: string; blob?: Blob; name?: string };
        if (data.leafenStudio === "input") saves.touched();
        if (data.leafenStudio === "input" && data.edit) saves.changed();
        // With nothing changed there is nothing to save, nor a version to make.
        else if (data.leafenStudio === "save") void changes().then((now) => (saves.now() !== "saved" || now !== savedAt ? save() : undefined));
        else if (data.leafenStudio === "print" && Array.isArray(data.pages)) printPages(data.pages, String(data.title ?? current));
        else if (data.leafenStudio === "download" && data.blob instanceof Blob) download(data.blob, renamedAfter(current, String(data.name || current)));
      };
      window.addEventListener("message", heard);
      void look();
      keysToDocument();
      saveAgain.current = () => void saves.settle();
      // What the drive hasn't is the studio's document as it is now: a save waiting its turn reads it only as it goes.
      const unsaved = async () => {
        const { bytes: out, asHwpx } = await savedBytes(studio, hwpx, unsealed?.password);
        return { bytes: out, name: asHwpx ? current.replace(/\.hwp$/iu, ".hwpx") : current };
      };
      leaving.current = { settle: saves.settle, finish: saves.finish, letGo, unsaved };
      // What a page of it left here, not in the drive yet (leftSaves.ts).
      if (latest.current?.changed && !here) saves.changed();
      // A version restored is the file's newest again under the lock, in the
      // form it has — what is unsaved saved first, as its own version, or
      // nothing is restored — and the editor opens the file again.
      restore.current = async (version: string) => {
        if (!(await saves.finish())) throw new Said(t("versions.unsaved"));
        await held.under((at) => at.restoreVersion(lock, version));
        await letGo();
        openAgain(fileNow, "restored");
      };
      // Left untouched, the editor saves what is unsaved and lets the file go
      // — only once it is saved: a save that fails keeps the file held and
      // the changes in the studio, and says so.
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
        window.clearInterval(watch);
        saves.stop();
        reach.stop();
        letEdit();
        release();
        release = () => undefined;
        leaving.current = null;
        setReleased(true);
      };
      stopIdle = watchIdle(idle);
    })().catch((error: unknown) => {
      if (!live) return;
      if (error instanceof NotOpened && error.status === 404) return askForAccess(first);
      setPhase(error instanceof NotOpened && error.reason === "domainPolicy" ? { kind: "message", key: "home.off" }
        : { kind: "message", key: "editor.failed", values: { message: saidOf(error) } });
    });
    return () => {
      live = false;
      stopWatch();
      stopIdle();
      stopSaves();
      stopReach();
      letEdit();
      setStudioOpen(null);
      window.clearInterval(watch);
      window.removeEventListener("message", heard);
      unplace();
      release();
    };
  }, [first, told]);
  const held = useCallback(() => (latest.current?.changed ? null : latest.current), []);
  const readingPrints = useMemo(() => ({ print: () => window.print(), keep: () => undefined, look: async () => null, bytes: () => latest.current?.bytes ?? null }), []);
  const toLeave = useCallback(() => leaving.current, []);
  const shared = useCallback(() => wantedPages.current(), []);
  const stands = useFileStands({ fileId, name, facts, mark: { mark: "H", kindClass: "kind-hwp" }, reading: phase.kind === "reading", banner, open: beside === "approvals", onOpen: () => setBeside("approvals") });
  // What becomes of the file elsewhere meanwhile — the trash, a new name, the person's access — as the other editors tell it (fileFate.tsx).
  const fate = useFileFate({ user: session.user.id, fileId, name, facts, phase: phase.kind, released, state, unsent, leaving: toLeave, onNamed: named, onFile: stands.heard, pagesWanted: wantedPages });
  const ext = /\.hwpx$/iu.test(name) ? "hwpx" : "hwp";
  const settle = useCallback(() => leaving.current?.finish() ?? Promise.resolve(true), []);
  const letGo = useCallback(() => leaving.current?.letGo() ?? Promise.resolve(), []);
  const { page, over } = useFilePage({
    fileId, name, home: "hwp", facts, session, language, settle, letGo, download,
    onRename: useCallback(() => setNaming(true), []), onVersions: useCallback(() => setVersions(true), []),
    onComment: useCallback(() => setBeside("comments"), []), onPresent: useCallback(() => undefined, []),
    onFullScreen: useCallback(() => void stage.current?.closest(".office-stage")?.requestFullscreen?.().catch(() => undefined), []), onTemplates: null,
    onPane: setBeside, onShared: shared,
  });
  // The office's menu bar and toolbar over the studio, in place of its own (menus/hangul.ts).
  const menus = useHangulMenus({ studio: released ? null : studioOpen, waiting: holding, page, korean: /^ko\b/iu.test(language), hwpx: ext === "hwpx", stem: name });
  // Read and not edited, the file has a document viewer's menus (menus/reading.tsx); its pages print as drawn.
  const reads = useReadingMenus({ kind: "hwp", hwpx: ext === "hwpx", page, reading: phase.kind === "reading", taken: facts?.capabilities?.canDownload !== false, held: kept?.held,
    editor: editsFile(facts), prints: readingPrints, base: null });
  return (
    <div className="office">
      {fate}
      <EditorHead
        fileId={fileId}
        name={name}
        format={name ? { mark: "H", kindClass: "kind-hwp", ext, home: "hwp" } : null}
        facts={facts}
        state={phase.kind === "editing" ? (away && state === "saved" ? "away" : state) : phase.kind === "reading" ? "readOnly" : null}
        failing={failing}
        session={session}
        leaving={toLeave}
        menus={menus.bar ?? reads.bar}
        naming={naming}
        onNaming={setNaming}
        onNamed={named}
        onDetails={page.details}
        detailsShown lock={stands.lock("head")}
        onComments={() => setBeside(beside === "comments" ? null : "comments")}
        onVersions={() => setVersions(true)}
        onShared={shared}
        coming={coming.mark}
      />
      {versions && (
        <VersionHistory fileId={fileId} name={name} parent={facts?.parents?.[0]} reading={readingAs} held={held} language={language}
          canRestore={(phase.kind === "editing" ? !released : kept !== null) && restore.current !== null}
          onRestore={(version) => restore.current ? restore.current(version) : Promise.reject(new Said(t("versions.cantRestore")))}
          onClose={() => setVersions(false)} />
      )}
      <div>
      {menus.tools}
      <Band fileId={fileId} failing={released ? null : failing}
        free={free} banner={stands.banner} said={kept?.said} holder={holder} keptApart={keptApart} failure={failure} onHere={() => takeHere.current()} onClose={() => setBanner(null)} />
      {stands.band}
      </div>
      {unsavedAtIdle && <UnsavedAtIdle onKeep={() => setUnsavedAtIdle(false)} onSave={() => (setUnsavedAtIdle(false), saveAgain.current())} />}
      {released && <Released />}
      {signedOut && <SignedOut email={session.user.email} onDownload={unsent ? () => download(unsent.bytes, unsent.name) : undefined} />}
      {over}
      {menus.over}
      <div className={`office-body${beside ? " with-comments" : ""}`}>
      <HangulStage fileId={fileId} phase={phase} asked={asked} pagesWaited={waitsForPages(banner)} looked={looked} opening={opening} stage={stage} pages={pages} />
      {beside === "comments" ? <CommentsPanel fileId={fileId} mayComment={facts?.capabilities?.canComment !== false} onClose={() => setBeside(null)} />
        : beside && <DrivePane key={beside} fileId={fileId} which={beside} {...(beside === "approvals" ? stands.pane : {})} onClose={() => setBeside(null)} />}
      </div>
    </div>
  );
}
