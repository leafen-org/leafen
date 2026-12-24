// Where the person is, for an app's screen: never the browser's to give it.
// The browser keeps one answer for the whole of the server's address, so once
// someone let a page of theirs know where they are, an app's frame let ask was
// told without a word (Chrome). The frame is let nothing, then; the app's page
// asks the page around it over a channel of Leafen's own script
// (internal/appframe/location.go, which has what is said on it), and this is
// that page's side: it has the person asked for this app, once, reads the
// place itself, by the browser's own leave to Leafen, and hands it in.
//
// What they said is asked of whoever keeps it before each reading, and every
// few seconds while the app follows them: taken back on another device, the app
// stopped or its part closed by the administrator, the reading ends. It rests
// while the page is out of sight, and ends with the app's page.

import { asksLocation, countUnasked, followLocationAsk, locationAnswered, mayAskLocation } from "./locationAsked";
import { systemRefusedLocation } from "./locationRefused";

/** What the person said: "" is someone not asked yet. */
export type LocationSaid = "yes" | "no" | "";

export type LocationKept = {
  /** What stands now; undefined where the app may not ask at all. Throws where that can't be told. */
  read: () => Promise<LocationSaid | undefined>;
  /** Asks the person, and keeps what they said; "" where they said nothing. */
  ask: () => Promise<LocationSaid>;
  /** Told how it stands as it is first known and as it changes: "denied" where the app hears no with nothing asked. */
  stands?: (now: PermissionState) => void;
};

type Asked = { ask: number; watch: boolean; options: PositionOptions };
type Failure = { code: 1 | 2 | 3; message: string };

const refused: Failure = { code: 1, message: "User denied Geolocation" };
const nowhere: Failure = { code: 2, message: "Position unavailable" };
const late: Failure = { code: 3, message: "Timeout expired" };

/** How long what was said is taken to stand, while the app follows its person. */
const standsMs = 5_000;

const changedEvent = "leafen:app-location";
/** What was said is kept for the whole browser: each page of it hears of a change (its apps' own channel, never an app's). */
const changes = typeof BroadcastChannel === "function" ? new BroadcastChannel(changedEvent) : undefined;

/** Says that what the person lets an app know changed here, by the app's own name for it: the pages that read for it look anew at once. */
export function locationChanged(app: string): void {
  window.dispatchEvent(new CustomEvent(changedEvent, { detail: app }));
  changes?.postMessage(app);
}

const plain = ({ coords, timestamp }: GeolocationPosition) => ({ timestamp, coords: {
  latitude: coords.latitude, longitude: coords.longitude, altitude: coords.altitude, accuracy: coords.accuracy,
  altitudeAccuracy: coords.altitudeAccuracy, heading: coords.heading, speed: coords.speed } });

/**
 * Why no app may know where the person is whatever they say, as the page itself sees it: the browser tells it only to a
 * page opened at an https address ("insecure"), or was told not to tell Leafen ("browser"); "" for neither.
 */
export async function locationShut(): Promise<"insecure" | "browser" | ""> {
  if (!window.isSecureContext || !navigator.geolocation) return "insecure";
  return await browserSays() === "denied" ? "browser" : "";
}

/** What the browser says of Leafen's own asking, "prompt" where it doesn't say. */
async function browserSays(): Promise<PermissionState> {
  return await navigator.permissions?.query({ name: "geolocation" }).then(({ state }) => state, () => "prompt" as const) ?? "prompt";
}

/** What stands where an app may not ask at all: it is told so at once. */
export const asksNoLocation: LocationKept = { read: async () => undefined, ask: async () => "" };

/** The features an app's manifest names, without the one no frame is let ask the browser. */
export const withoutLocation = (device: readonly string[]) => device.filter((each) => each !== "geolocation");

/** Answers what an app's frame asks of where its person is; `app` names it among this browser's (locationChanged). Returns what ends it. */
export function followAppLocation(frame: HTMLIFrameElement, app: string, kept: LocationKept): () => void {
  let port: MessagePort | undefined;
  // What the app reads now, by its own number for it, and how each is ended.
  const reading = new Map<number, { watch: boolean; begun?: boolean; end?: () => void }>();
  let said: LocationSaid | undefined, saidAt = Number.NEGATIVE_INFINITY, told = "", looking = 0;
  let asking: Promise<LocationSaid> | undefined;

  const tell = (message: object) => port?.postMessage(message);
  const end = (ask: number) => {
    reading.get(ask)?.end?.();
    reading.delete(ask);
  };
  const endAll = (why?: Failure) => {
    // One that waits for the person's answer goes by that.
    for (const [ask, { begun }] of [...reading]) {
      if (why && !begun) continue;
      end(ask);
      if (why) tell({ ask, error: why });
    }
  };
  /** What stands now, asked anew where it was a while ago; what can't be told stands as it was. */
  const stands = async (anew = false): Promise<LocationSaid | undefined> => {
    if (anew || performance.now() - saidAt > standsMs) {
      const now = await kept.read().catch(() => (saidAt < 0 ? undefined : said));
      if (now !== said || saidAt < 0) {
        said = now;
        saidAt = performance.now();
        void state();
      }
      saidAt = performance.now();
    }
    return said;
  };
  /** Has the app's page hear how it stands, as the browser would say it. */
  const state = async () => {
    const browser = said === "no" || said === undefined || await locationShut() ? "denied" : await browserSays();
    const now = browser === "denied" ? "denied" : said === "yes" ? browser : "prompt";
    if (now !== told) tell({ state: told = now });
    kept.stands?.(now);
  };
  const look = async () => {
    if (await stands(true) !== "yes") endAll(refused);
  };
  /** Looks at what stands now and then, for as long as the app reads where its person is. */
  const follow = () => {
    const reads = [...reading.values()].some(({ begun }) => begun) && document.visibilityState === "visible";
    if (reads === Boolean(looking)) return;
    window.clearInterval(looking);
    looking = reads ? window.setInterval(() => (follow(), looking && void look()), standsMs) : 0;
  };

  const read = ({ ask, watch, options }: Asked) => {
    const one = reading.get(ask);
    // Asked again as its page came back while the person still had the question before them, it is read once.
    if (!one || one.begun) return;
    const came = (position: GeolocationPosition) => {
      locationAnswered();
      if (reading.get(ask) !== one || !frame.isConnected) return end(ask);
      if (!watch) end(ask);
      tell({ ask, position: plain(position) });
      if (told !== "granted") void state();
    };
    const failed = (why: Failure | GeolocationPositionError) => {
      // Followed, it is timed out while the person reads the question, and goes on as they answer it.
      if (why.code === 3 && watch && asksLocation()) return;
      if (why.code === 2) locationAnswered();
      if (reading.get(ask) !== one) return;
      const { code, message } = systemRefusedLocation(why) ? refused : why;
      if (!watch || code === 1) end(ask);
      tell({ ask, error: { code, message } });
      void state();
    };
    // Followed, it rests while the page is out of sight.
    const begin = () => {
      if (!watch) {
        const { timeout, ...rest } = options;
        const counted = timeout !== undefined && timeout > 0 && Number.isFinite(timeout) && mayAskLocation();
        if (counted) one.end = countUnasked(timeout, () => failed(late));
        return navigator.geolocation.getCurrentPosition(came, failed, counted ? rest : options);
      }
      const id = navigator.geolocation.watchPosition(came, failed, options);
      one.end = () => navigator.geolocation.clearWatch(id);
    };
    one.begun = true;
    begin();
    follow();
    if (!watch) return;
    const seen = () => {
      if (reading.get(ask) !== one) return document.removeEventListener("visibilitychange", seen);
      one.end?.();
      one.end = undefined;
      if (document.visibilityState === "visible") void stands(true).then((now) => {
        if (now !== "yes") endAll(refused);
        else if (reading.get(ask) === one && !one.end && document.visibilityState === "visible") begin();
      });
      follow();
    };
    document.addEventListener("visibilitychange", seen);
  };

  const asked = async (what: Asked) => {
    reading.set(what.ask, { watch: what.watch });
    const no = (why: Failure) => {
      if (!reading.has(what.ask)) return;
      end(what.ask);
      tell({ ask: what.ask, error: why });
    };
    if (!navigator.geolocation) return no(nowhere);
    await followLocationAsk();
    // What the browser would refuse Leafen, no one is asked about.
    if (await locationShut()) return no(refused);
    let now = await stands();
    // Said elsewhere a moment ago, it isn't asked here again.
    if (now === "") now = await stands(true);
    if (now === "") {
      asking ??= kept.ask().catch(() => "" as const).finally(() => { asking = undefined; });
      now = await asking;
      if (now) {
        said = now;
        saidAt = performance.now();
        locationChanged(app);
        void state();
      }
    }
    if (now !== "yes") return no(refused);
    read(what);
  };

  const heard = (event: MessageEvent) => {
    if (event.source !== frame.contentWindow || event.origin !== "null" || (event.data as { leafen?: unknown } | null)?.leafen !== "location") return;
    const [came] = event.ports;
    if (!came) return;
    // A page of the app's opened since: what the one before followed ends with it.
    endAll();
    port = came;
    told = "";
    const mine = came;
    came.onmessage = ({ data }: MessageEvent<Partial<Asked> & { stop?: unknown; gone?: unknown }>) => {
      if (mine !== port || typeof data !== "object" || data === null) return;
      if (data.gone) endAll();
      else if (typeof data.stop === "number") end(data.stop);
      else if (typeof data.ask === "number" && !reading.has(data.ask)) void asked({ ask: data.ask, watch: data.watch === true, options: data.options ?? {} });
    };
    void stands().then(state);
  };
  const changed = (what: unknown) => {
    if (what !== app) return;
    // Taken back, what is read ends at once; let again, the app hears it may.
    void look();
  };
  const here = (event: Event) => changed((event as CustomEvent<unknown>).detail);
  const elsewhere = (event: MessageEvent<unknown>) => changed(event.data);
  if (kept.stands) void stands().then(state);
  window.addEventListener("message", heard);
  window.addEventListener(changedEvent, here);
  changes?.addEventListener("message", elsewhere);
  return () => {
    endAll();
    port = undefined;
    window.clearInterval(looking);
    window.removeEventListener("message", heard);
    window.removeEventListener(changedEvent, here);
    changes?.removeEventListener("message", elsewhere);
  };
}
