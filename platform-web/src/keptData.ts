// What an app's screen leaves in this browser for its next opening, to draw
// from at once while its action reads how things stand now: the screen, a
// frame with no origin, has no storage, and asks this page for it
// (sdk/platform/ui/leafen.js remember, recall, forget):
//
//   screen → frame: { leafen: "remember", id, key, text, unsent? }  (answered { leafen: "result", id, ok, kept })
//                 | { leafen: "recall", id, key }          (answered { leafen: "result", id, ok, text?, version? })
//                 | { leafen: "recall", id, unsent: true } (answered { leafen: "result", id, ok, left? }, a list of { key, text, version })
//                 | { leafen: "forget", id, key? }         (answered { leafen: "result", id, ok })
//
// Whose it is this page says, never the screen: its person's, its app's as it
// is installed and allowed now, and the workspace's whose page it is drawn in
// (shared-web appDataKept.ts). What the screen says no server has yet
// (`unsent`) another version of the app has too, told which one left it, while
// the person took nothing back that the app asks for. It answers only once the server gave the app
// to the person, as nothing of the app is drawn before. Where the browser
// keeps nothing — a private window that allows none, a place whose person is
// signed in elsewhere than here (the phone app's page, seat.ts), whose
// sign-out wouldn't reach it —, a screen is told so as it is told that
// nothing was left, and goes on without. A guest has none (guest.ts).
import { appDataAt, emptyAppPlace, keepAppData, MOST_KEPT, openAppPlace, unsentAt, type AppPlace } from "@leafen/shared-web/appDataKept";
import { loadSession, otherSessions } from "@leafen/shared-web/authSessionStore";
import type { Session } from "@leafen/shared-web/authWire.generated";
import { lets, type Held, type Use } from "./uses";

/** The most a screen waits to hear what it left: past it, as where there is nothing, for the screen to go on. */
const RECALL_MS = 1_000;

/** An app as the server tells it to its person: which, its version, the package installed now, what it uses, what they let it do of that, and whether they are to be asked that again. */
export type AppNow = { id?: string; version?: string; digest?: string; uses?: Use[]; held?: Held; outgrown?: boolean };

type Keeping = {
  slug: string;
  app: AppNow;
  session: Session;
  /** The workspace whose page the screen is drawn in, once the page said: "" for the app's own page, undefined where it isn't known. */
  workspace: () => Promise<string | undefined>;
  /** Says something to the screen. */
  say: (message: object) => void;
};

/** Takes a message of the screen's where it is one of those above, and says whether it was. */
type Takes = (message: { leafen: string; id?: unknown; key?: unknown; text?: unknown; unsent?: unknown }) => boolean;

const isKey = (key: unknown): key is string => typeof key === "string" && key.length > 0 && key.length <= MOST_KEPT.name;
const signedInHere = (userId: string) => [loadSession(), ...otherSessions()].some((held) => held?.user.id === userId);

/** Keeps what an app's screen leaves, and answers it what it left. */
export function keepsData({ slug, app: { id: app = "", version = "", digest, uses = [], held, outgrown }, session, workspace, say }: Keeping): Takes {
  const of = `${digest} ${JSON.stringify(Object.entries(held ?? {}).sort(([one], [other]) => (one < other ? -1 : 1)))}`;
  // Opened as the screen first asks: most apps leave nothing.
  let opening: Promise<AppPlace | null> | undefined;
  const opened = async (): Promise<AppPlace | null> => {
    const where = await workspace(), user = session.user.id;
    if (!digest || where === undefined || !signedInHere(user)) return null;
    const place = { user, slug, workspace: where };
    // Taken back is what the app still asks for and they let it before: not what another version asks for no more, nor
    // what they are only to be asked again.
    const tookBack = (before: object) => !outgrown && uses.some((use) => lets(before as Held, use) && !lets(held ?? {}, use));
    return await openAppPlace(place, { of, app, version, lets: outgrown ? undefined : held ?? {} }, tookBack) ? place : null;
  };
  // What is asked is done in the order it was, a text read after it was left included.
  let last: Promise<unknown> = Promise.resolve();
  const inTurn = <T>(otherwise: T, does: (place: AppPlace) => Promise<T>): Promise<T> => {
    const done = last.then(async () => {
      const place = await (opening ??= opened());
      return place ? does(place) : otherwise;
    });
    last = done.catch(() => undefined);
    return done.catch(() => otherwise);
  };
  return ({ leafen, id, key, text, unsent }) => {
    if (leafen !== "remember" && leafen !== "recall" && leafen !== "forget") return false;
    if (typeof id !== "number") return true;
    const answer = (told: object) => say({ leafen: "result", id, ok: true, ...told });
    if (leafen === "remember") {
      // Longer than a place holds, it isn't held here either while the ones before it are kept.
      if (!isKey(key) || typeof text !== "string" || key.length + text.length > MOST_KEPT.characters) answer({ kept: false });
      else void inTurn(false, (place) => keepAppData(place, of, key, text, unsent === true)).then((kept) => answer({ kept }));
    } else if (leafen === "recall") {
      const late = new Promise<undefined>((done) => { setTimeout(done, RECALL_MS); });
      if (unsent === true) void Promise.race([inTurn(undefined, (place) => unsentAt(place, of)), late]).then((left) => answer(left ? { left } : {}));
      else void Promise.race([isKey(key) ? inTurn(undefined, (place) => appDataAt(place, of, key)) : undefined, late]).then((left) => answer(left ?? {}));
    } else {
      const gone = key === undefined ? inTurn(false, (place) => emptyAppPlace(place, of)) : isKey(key) ? inTurn(false, (place) => keepAppData(place, of, key, null)) : undefined;
      void Promise.resolve(gone).then(() => answer({}));
    }
    return true;
  };
}
