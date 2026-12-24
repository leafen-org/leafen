// Who else is editing a file, and letting go of one: a file opened to read
// while someone holds it says who and since when, tells when they are done,
// and who holds it then if someone else takes it first; an editor left
// untouched saves and lets the file go, so another can edit it. One person
// edits a file at a time; these make the wait short.
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { t } from "./i18n";
import type { EditorHolder, EditorState } from "./editorWire.generated";

export type Holder = EditorHolder;

/**
 * How long an editor may sit untouched before it saves and lets the file go:
 * thirty minutes, the WOPI lock's length. An editor that is gone renews its
 * lock no more, and the lock lapses within minutes (hold.ts).
 */
export const idleRelease = 30 * 60_000;

const watchEvery = 15_000;

/** The banner for a file someone else is editing. */
export function holderNote(holder: Holder | null): string {
  if (!holder) return t("editor.lockedElsewhere");
  if (holder.me) return t("presence.editingElsewhereMe");
  const minutes = Math.max(1, Math.round((Date.now() - new Date(holder.since).getTime()) / 60_000));
  return t("presence.editingBy", { name: holder.displayName || holder.emailAddress, minutes: Number.isFinite(minutes) ? minutes : 1 });
}

/**
 * Asks now and then who holds the file, and tells it: null while no one does. It goes on once the file is free, as
 * someone else may take it before this person does — then only while the page shows, and as it is come back to.
 */
export function watchHolder(fileId: string, told: (holder: Holder | null) => void): () => void {
  let stopped = false;
  let free = false;
  const look = async () => {
    if (free && document.visibilityState !== "visible") return;
    try {
      const response = await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(fileId)}/editor`);
      if (!response.ok) return;
      const { editing } = (await response.json()) as EditorState;
      if (stopped) return;
      free = !editing;
      told(editing);
    } catch {
      // Asked again at the next turn.
    }
  };
  const back = () => void (free && look());
  const timer = window.setInterval(() => void look(), watchEvery);
  document.addEventListener("visibilitychange", back);
  return () => {
    stopped = true;
    window.clearInterval(timer);
    document.removeEventListener("visibilitychange", back);
  };
}

/**
 * Calls idle once the person has left the editor untouched for
 * idleRelease: no key, press or scroll in the page, nor in the Hangul
 * studio's frame (its bridge tells each key).
 */
export function watchIdle(idle: () => void): () => void {
  let last = Date.now();
  const touched = () => {
    last = Date.now();
  };
  const told = (event: MessageEvent) => {
    if ((event.data as { leafenStudio?: string } | null)?.leafenStudio === "input") touched();
  };
  const kinds = ["keydown", "pointerdown", "wheel", "input"] as const;
  for (const kind of kinds) window.addEventListener(kind, touched, true);
  window.addEventListener("message", told);
  const timer = window.setInterval(() => {
    if (Date.now() - last >= idleRelease) {
      window.clearInterval(timer);
      idle();
    }
  }, 30_000);
  return () => {
    for (const kind of kinds) window.removeEventListener(kind, touched, true);
    window.removeEventListener("message", told);
    window.clearInterval(timer);
  };
}

/**
 * Left untouched, an editor saves what is unsaved and lets the file go (`rest`) — only once it is saved: a save that
 * fails keeps the file held and the changes in the editor, says so (`unsaved`), and it waits again. Answers what stops it.
 */
export function letGoIdle(
  saves: { now: () => string; settle: () => Promise<unknown> }, held: { retake: () => Promise<unknown> }, does: { live: () => boolean; unsaved: () => void; rest: () => void },
): () => void {
  let stop: () => void = () => undefined;
  const idle = async () => {
    if (saves.now() !== "saved") {
      await held.retake();
      await saves.settle();
    }
    if (!does.live()) return;
    if (saves.now() === "saved") return does.rest();
    does.unsaved();
    stop = watchIdle(idle);
  };
  stop = watchIdle(idle);
  return () => stop();
}
