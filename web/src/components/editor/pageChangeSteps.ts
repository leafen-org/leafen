import type { NativePageMetadataChange } from "@/lib/nativePageMetadata";
import type { Page } from "@/types";
import { presentationBefore, type PagePresentationChange } from "../page/pagePresentation";
import { noteNameTyped } from "./nameRunSteps";
import { nativeEditorScope, recordInNativeEditorScope } from "./nativeEditorUndoScopes";
import { pageEditorOpenHere } from "./nativeTiptapFocus";
// With it, the histories of the screens with no page open (the home, the library).
import "@/lib/surfaceUndo";
import { asPartOfStep, historyPageLeftBy, notePageHistoryStep, withinAnotherStep, type NotedStep } from "./pageUndo";

// A change a person makes to a page, or a database's page, from outside its body — a menu's, the sidebar's, its head's:
// its look, its lock, its place, the archive, the trash, a copy of it — is one step of the history ⌘Z takes from
// (historyPageOf), wherever it was pressed. Each is noted once, where it is written: a page's by its one write
// (usePageMenuActions changePageMetadata), a database's page's by its own.

type Step = (forward: boolean) => Promise<boolean>;
/** What a notice offers back: the trash's "복원하기", the archive's "보관 취소", a move's "실행 취소". */
type NoticedChange = "trash" | "archive" | "move";

let noted = 0;
type Noticed = Pick<NotedStep, "drop"> & { along: Step[] };
const noticed = new Map<string, Noticed>();
// Only a recent change's notice is still up.
const MOST_NOTICED = 50;

function keepNoticed(notice: NoticedChange, pageId: string, step: Noticed) {
  noticed.set(`${notice}:${pageId}`, step);
  if (noticed.size > MOST_NOTICED) noticed.delete(noticed.keys().next().value!);
}

/**
 * Notes a change as one step from its press, gone again if the server refuses it (`saving` false or thrown). One whose
 * notice offers it back (`notice`) is known by its page, for the button to take the step itself (takeNoticedBack).
 * `shown`: what the step does shows at the key and goes to the server behind the ones before it (notePageHistoryStep).
 * Gives the step as the history took it, for one that finds nothing of its own left to take back to leave it.
 */
export function noteChangeStep(pageId: string, saving: Promise<unknown>, step: Step,
  { notice, history, shown }: { notice?: NoticedChange; history?: string | null; shown?: boolean } = {}) {
  const along: Step[] = [];
  const taken = notePageHistoryStep(pageId, `change:${pageId}:${++noted}`,
    async (forward) => (await Promise.all([step, ...along].map((one) => one(forward)))).every(Boolean), history, shown);
  const refused = () => taken?.drop();
  void saving.then((done) => { if (done === false || done === null) refused(); }, refused);
  if (taken && notice) keepNoticed(notice, pageId, { drop: taken.drop, along });
  return taken;
}

/**
 * A change saved to what a page shows — its look, a name — as one step from its press (noteChangeStep): ⌘Z saves what
 * it replaced, ⌘⇧Z the change again, each behind the save it follows. Noted only once the server had answered, a ⌘Z
 * right after an icon was picked did nothing, or took back what was done before it, and none came while the server was
 * out of reach.
 */
export function noteSavedChange<Change>(pageId: string, saving: Promise<unknown>, before: Change, after: Change, save: (change: Change) => Promise<unknown>) {
  noteChangeStep(pageId, saving, (forward) => save(forward ? after : before).then((done) => done !== false, () => false));
}

/**
 * A rename in a popover is one step however many keys saved it, from its closing: from the name it opened with to the
 * last one given to be saved, or the last the server took of them. `save` is given the name a step leaves too, which a
 * row's name goes over, another's words saved since staying.
 */
export function renameStep<Name>(pageId: string, before: Name, same: (left: Name, right: Name) => boolean, save: (name: Name, over: Name) => Promise<unknown>) {
  let after = before, last: Promise<Name | null> = Promise.resolve(null);
  return {
    /** A name on its way to the server; `saving` false, null or thrown, it was refused. */
    saved(name: Name, saving: Promise<unknown>) {
      after = name;
      const written = saving.then((result) => (result === false || result === null ? null : name), () => null);
      last = Promise.all([last, written]).then(([earlier, now]) => now ?? earlier);
    },
    close() {
      if (same(after, before)) return;
      const taken = last.then((name) => { after = name ?? after; return name !== null; });
      noteChangeStep(pageId, taken, (forward) => save(forward ? after : before, forward ? before : after).then((done) => done !== false, () => false));
    },
  };
}

/** A page or a database's page sent to the trash: a step of the page it leaves open (historyPageLeftBy), with its "복원하기". */
export function noteTrashStep(pageId: string, saving: Promise<unknown>, step: Step) {
  noteChangeStep(pageId, saving, step, { notice: "trash", history: historyPageLeftBy(pageId), shown: true });
}

/** Another page going to the trash with one just sent there, a database's with the one it is used with: its ⌘Z and ⌘⇧Z take both. */
export function trashAlong<T>(pageId: string, change: (trash: boolean) => Promise<T>): Promise<T> {
  noticed.get(`trash:${pageId}`)?.along.push((forward) => change(forward).then((done) => done !== false, () => false));
  return asPartOfStep(() => change(true));
}

/**
 * What a notice's button takes back is the step the notice told of, as ⌘Z does: the next ⌘Z goes on to the step before
 * it and ⌘⇧Z makes the change again. With something done since, which stays, the step leaves the history alone. `write`
 * makes no step of its own.
 */
export function takeNoticedBack<T>(notice: NoticedChange, pageId: string, write: () => T): T {
  noticed.get(`${notice}:${pageId}`)?.drop(true);
  return asPartOfStep(write);
}

/**
 * A change that turns its page, open here, over to another editor — a lock makes it read only, its history the
 * reader's (readerPageHistory.ts); a database's page goes out as a page, or a page in as one. Made before the change,
 * while the page stands as it was, it notes the change as a step that stands in the history the page then has, and
 * goes along to the other each time it is taken: once the server has it, or, for one the page turns at the press of
 * (`atPress`, a lock), from then on, gone again if the server refuses it — noted only once answered, a ⌘Z right after
 * a lock did nothing. Any other page's is a step as noteChangeStep's, `shown` as that takes it.
 */
export function turningStep(page: { id: string; workspaceId: string }, userId: string) {
  const open = pageEditorOpenHere(page.id), scope = `${page.workspaceId}/${page.id}/${userId}`, before = nativeEditorScope(scope);
  return (saving: Promise<unknown>, change: Step, notice?: NoticedChange, { atPress = false, shown = false } = {}) => {
    if (withinAnotherStep()) return;
    if (!open) return noteChangeStep(page.id, saving, change, { notice, shown });
    const key = `turning:${page.id}:${++noted}`;
    const step = async (forward: boolean) => {
      const held = nativeEditorScope(scope);
      if (!await asPartOfStep(() => change(forward))) return false;
      void standInTurned(scope, held, key, step, forward ? "done" : "undone");
      return true;
    };
    if (atPress) {
      const stood = standInTurned(scope, before, key, step), refused = () => { void stood.then(() => nativeEditorScope(scope)?.drop(key)); };
      void saving.then((done) => { if (done === false || done === null) refused(); }, refused);
      return;
    }
    void saving.then(async (done) => {
      if (done === false || done === null) return;
      const stood = await standInTurned(scope, before, key, step, undefined, page.id);
      // Gone from here with its change — a row's peek closed as the row moved elsewhere —, its step is of the page it leaves.
      if (stood === "gone") return noteChangeStep(page.id, Promise.resolve(true), change, { notice, shown });
      // Taken back by its notice, the page turns back, its step going along as a step taken does.
      if (stood && notice) keepNoticed(notice, page.id, { along: [], drop: (taken) => {
        const held = nativeEditorScope(scope);
        held?.drop(key, taken);
        if (taken) void standInTurned(scope, held, key, step, "undone");
      } });
    }, () => undefined);
  };
}

const TURN_LOOKS_MS = 50, TURN_WAITS = 200, KEEPS_ITS_OWN = 40, GONE_FOR = 8;

/**
 * The step goes in the history the page is drawn with once it has turned, its editor taking steps by then; a page that
 * keeps its own (a row moved to another database) goes on in that. "gone" where `pageId`, asked about, is drawn here no
 * more for a while.
 */
async function standInTurned(scope: string, before: unknown, key: string, step: Step, handed?: "done" | "undone", pageId = ""): Promise<boolean | "gone"> {
  let missing = 0;
  for (let waited = 0; waited < TURN_WAITS; waited += 1) {
    const now = nativeEditorScope(scope);
    missing = pageId && !now && !pageEditorOpenHere(pageId) ? missing + 1 : 0;
    if (missing > GONE_FOR) return "gone";
    if (now && (now !== before || waited >= KEEPS_ITS_OWN) && recordInNativeEditorScope(scope, key, step, handed)) return true;
    await new Promise((resolve) => window.setTimeout(resolve, TURN_LOOKS_MS));
  }
  return false;
}

/**
 * A person's change to a page, by what puts back what it replaced (`save`): a name written in a rename box one for a
 * run of typing (noteNameTyped), one typed in its own field (`inTitle`) that field's (PageHeader). None for a place kept
 * for an order shown (keepLastEdit), or a page brought back from the trash, which takes back its going there; and none
 * for the page open, or one it is under (`holdsOpenPage`), going to the trash, which moves the screen on or holds it.
 */
export function notePageChange(page: Page, change: NativePageMetadataChange, saving: Promise<unknown>, save: (change: NativePageMetadataChange) => Promise<unknown>,
  { userId, holdsOpenPage, inTitle }: { userId: string; holdsOpenPage: boolean; inTitle: boolean }) {
  const written = (made: NativePageMetadataChange) => save(made).then((done) => done !== false, () => false);
  if (change.title !== undefined && !inTitle) {
    noteNameTyped(page.id, `page:${page.id}`, { title: page.title, spans: page.titleSpans ?? [] }, { title: change.title, spans: change.titleSpans ?? [] },
      ({ title, spans }) => written({ title, titleSpans: [...spans] }));
  }
  if (change.title !== undefined || change.keepLastEdit) return;
  // Brought back by its band or the library, not its notice (takeNoticedBack), its going there leaves the history.
  if (change.inTrash === false) return withinAnotherStep() ? undefined : noticed.get(`trash:${page.id}`)?.drop();
  if (change.inTrash) {
    if (!holdsOpenPage) noteTrashStep(page.id, saving, (forward) => written({ inTrash: forward }));
    return;
  }
  const { isLocked: locked } = change;
  if (locked !== undefined) return locked === page.isLocked ? undefined : turningStep(page, userId)(saving,
    (forward) => written({ isLocked: forward ? locked : !locked }), undefined, { atPress: true });
  const { isArchived, parentId, teamspaceId, position, inTrash: _trash, isLocked: _lock, keepLastEdit: _kept, title: _title, titleSpans: _spans, ...look } = change;
  const before: NativePageMetadataChange = {
    ...presentationBefore(page, look as PagePresentationChange),
    ...(isArchived === undefined ? {} : { isArchived: Boolean(page.archivedAt) }),
    ...(parentId === undefined && teamspaceId === undefined && position === undefined ? {}
      : { parentId: page.parentId ?? "", teamspaceId: page.teamspaceId ?? "", position: page.position }),
  };
  // One that leaves the page as it was is nothing to take back.
  if ((Object.keys(change) as (keyof NativePageMetadataChange)[]).every((key) => change[key] === before[key])) return;
  noteChangeStep(page.id, saving, (forward) => written(forward ? change : before), { shown: true, ...(isArchived ? { notice: "archive" } : {}) });
}

/** A copy made of a page: ⌘Z sends it to the trash and ⌘⇧Z brings it back, waiting for it while it is being made. */
export function noteCopyStep(pageId: string, copying: Promise<string | null | undefined>, sendToTrash: (copyId: string, trash: boolean) => Promise<boolean>) {
  noteChangeStep(pageId, copying, async (forward) => {
    const copy = await copying.catch(() => null);
    return copy ? sendToTrash(copy, !forward) : false;
  });
}
