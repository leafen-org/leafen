// Who else is editing a file, and letting go of one: a file opened to read
// while someone holds it says who and since when, and tells when they are
// done; an editor left untouched saves and lets the file go, so another can
// edit it. One person edits a file at a time; these make the wait short.
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { t } from "./i18n";

export type Holder = {
  displayName: string;
  emailAddress: string;
  since: string;
  me: boolean;
  /** The outside editor they have it open in, where others edit it together with them. */
  outsideEditor?: { id: string; name: string };
};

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

/** Asks now and then whether the file is still held; calls done once it is free. */
export function watchRelease(fileId: string, done: () => void, held: (holder: Holder) => void): () => void {
  let stopped = false;
  const look = async () => {
    if (stopped) return;
    try {
      const response = await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(fileId)}/editor`);
      if (response.ok) {
        const { editing } = (await response.json()) as { editing: Holder | null };
        if (!editing) {
          stopped = true;
          return done();
        }
        held(editing);
      }
    } catch {
      // Asked again at the next turn.
    }
  };
  const timer = window.setInterval(() => void look(), watchEvery);
  return () => {
    stopped = true;
    window.clearInterval(timer);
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
