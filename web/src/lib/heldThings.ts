import { useEffect, useState, useSyncExternalStore } from "react";
import { request } from "@/apiTransport";
import { bringInErrorCodes, bringInOperations, type HeldOnPage, type PageHeldThings } from "@/bringInWire.generated";
import { LeafenApiError } from "@/apiErrors";
import type { Session } from "@/types";

// What came in shut with an import — another site's screen, a step that sends
// outside, an automation — stands in a page by its ID alone (held_things.go on
// the server). The page asks once for all it has, keeps the answer beside the
// page and never in it, and asks again once the server says that something of
// the workspace was turned on or off: a page kept in this browser never shows
// an address that was turned off since.

const HELD_REVISION_EVENT = "leafen:held-revision";

/** The held things' revision the server's own awareness state tells the room, if it tells one. */
export function announcedHeldRevision(state: unknown) {
  const revision = (state as { leafenHeld?: { revision?: unknown } } | null)?.leafenHeld?.revision;
  return typeof revision === "number" && Number.isSafeInteger(revision) && revision > 0 ? revision : 0;
}

/** Tells the screens showing a page that something of it was turned on or off. */
export function announceHeldRevision(pageId: string, revision: number) {
  if (typeof window !== "undefined") window.dispatchEvent(new CustomEvent(HELD_REVISION_EVENT, { detail: { pageId, revision } }));
}

/** The ID a block's content or a step names a held thing by, "" for none. */
export function heldIdOf(content: { held?: unknown } | null | undefined): string {
  const held = content?.held;
  if (typeof held === "string") return held;
  const id = (held as { id?: unknown } | null | undefined)?.id;
  return typeof id === "string" ? id : "";
}

/** What a visitor of a published page is told in the content itself: the names of the sites, with nothing to turn it on by. */
export function heldSitesOf(content: { held?: unknown } | null | undefined): string[] | null {
  const held = content?.held as { id?: unknown; to?: unknown } | null | undefined;
  if (!held || typeof held !== "object" || typeof held.id === "string") return null;
  return Array.isArray(held.to) ? held.to.filter((site): site is string => typeof site === "string") : [];
}

export type PageHeld = { state: "loading" | "ready" | "failed"; things: ReadonlyMap<string, HeldOnPage> };

const NONE: PageHeld = { state: "loading", things: new Map() };

/** One page's held things, asked for while something shows one. */
class PageHeldStore {
  private held: PageHeld = NONE;
  private readonly listeners = new Set<() => void>();
  private asked = 0;
  constructor(private readonly session: Session, private readonly pageId: string) {}

  readonly get = () => this.held;

  readonly subscribe = (listener: () => void) => {
    this.listeners.add(listener);
    if (this.listeners.size === 1) window.addEventListener(HELD_REVISION_EVENT, this.heard);
    if (this.held === NONE && !this.asked) this.read();
    return () => {
      this.listeners.delete(listener);
      if (!this.listeners.size) {
        window.removeEventListener(HELD_REVISION_EVENT, this.heard);
        stores.get(this.session)?.delete(this.pageId);
      }
    };
  };

  private readonly heard = (event: Event) => {
    if ((event as CustomEvent<{ pageId: string }>).detail?.pageId === this.pageId) this.read();
  };

  /** Asks again. An answer to an earlier ask that comes late is left. */
  read() {
    const asked = ++this.asked;
    request<PageHeldThings>(bringInOperations.heldOnPage.path.replace("{pageId}", encodeURIComponent(this.pageId)),
      { method: bringInOperations.heldOnPage.method }, this.session).then(
      ({ things }) => { if (asked === this.asked) this.take(things, true); },
      () => { if (asked === this.asked) this.tell({ state: "failed", things: this.held.things }); },
    );
  }

  /** Takes what an answer says of some or all of the page's. */
  take(things: readonly HeldOnPage[], all: boolean) {
    const next = new Map(all ? [] : this.held.things);
    for (const thing of things) next.set(thing.thing.id, thing);
    this.tell({ state: "ready", things: next });
  }

  private tell(held: PageHeld) {
    this.held = held;
    for (const listener of this.listeners) listener();
  }
}

const stores = new WeakMap<Session, Map<string, PageHeldStore>>();

function storeOf(session: Session, pageId: string) {
  const pages = stores.get(session) ?? new Map<string, PageHeldStore>();
  stores.set(session, pages);
  const store = pages.get(pageId) ?? new PageHeldStore(session, pageId);
  pages.set(pageId, store);
  return store;
}

const noSubscribe = () => () => {};

/** The held things of a page, while `wanted` says something here shows one. */
export function usePageHeld(session: Session | null, pageId: string, wanted: boolean): PageHeld {
  const store = wanted && session && pageId ? storeOf(session, pageId) : null;
  return useSyncExternalStore(store?.subscribe ?? noSubscribe, store?.get ?? (() => NONE));
}

/** Asks again for a page's, which couldn't be read. */
export function readPageHeldAgain(session: Session, pageId: string) {
  stores.get(session)?.get(pageId)?.read();
}

/** Those of a page, asked for at a press. */
export async function readPageHeld(session: Session, pageId: string): Promise<readonly HeldOnPage[]> {
  const { things } = await request<PageHeldThings>(bringInOperations.heldOnPage.path.replace("{pageId}", encodeURIComponent(pageId)),
    { method: bringInOperations.heldOnPage.method }, session);
  return things;
}

/** Turns some of a page's on, for everyone. */
export async function turnOnPageHeld(session: Session, pageId: string, ids: readonly string[]): Promise<readonly HeldOnPage[]> {
  const { things } = await request<PageHeldThings>(bringInOperations.openHeldOnPage.path.replace("{pageId}", encodeURIComponent(pageId)),
    { method: bringInOperations.openHeldOnPage.method, body: JSON.stringify({ ids }) }, session);
  stores.get(session)?.get(pageId)?.take(things, false);
  return things;
}

/** Whether something wasn't done because it came in turned off. */
export function shutRefusal(error: unknown): boolean {
  return error instanceof LeafenApiError && error.code === bringInErrorCodes.heldShut;
}

/** Whether a step of a button or an automation came in turned off and is still, as far as what was read of it says. */
export function heldStepsWaiting(document: unknown): boolean {
  const actions = (document as { actions?: unknown } | null | undefined)?.actions;
  return Array.isArray(actions) && actions.some((step: { held?: unknown }) => heldIdOf(step) !== "" && (step.held as { state?: unknown }).state !== "open");
}

/** What someone was asked to turn on, and left off; `settings` where they went to give what it lacks. */
export class StaysOffError extends Error {
  constructor(readonly settings: boolean) { super("It was left turned off."); }
}

/** A button that didn't run because a step of it came in turned off, with the page whose held things say which. */
export class ButtonShutError extends Error {
  constructor(readonly pageId: string, readonly session: Session) { super("A step of the button came in turned off."); }
}

/** Runs a database's button; one that came in turned off says so with where to ask about it. */
export async function runSayingShut<T>(session: Session, pageId: string, run: () => Promise<T>): Promise<T> {
  try {
    return await run();
  } catch (error) {
    if (shutRefusal(error)) throw new ButtonShutError(pageId, session);
    throw error;
  }
}

/** Counts how often the page's held things changed, for what is asked for elsewhere (an HTML file's frame). */
export function useHeldRevision(pageId: string): number {
  const [revision, setRevision] = useState(0);
  useEffect(() => {
    const heard = (event: Event) => { if ((event as CustomEvent<{ pageId: string }>).detail?.pageId === pageId) setRevision((n) => n + 1); };
    window.addEventListener(HELD_REVISION_EVENT, heard);
    return () => window.removeEventListener(HELD_REVISION_EVENT, heard);
  }, [pageId]);
  return revision;
}
