// An app asks where its person is (the browser's own navigator.geolocation in
// its screen; shared-web appLocation.ts), and is told only what this page says
// for them: asked here once for each app, over its screen, in Leafen's words.
// What they say is kept by the server (internal/platform/location.go) and
// changed in the window of what the app does (allow.ts); a guest's stands
// while their visit does, in this tab alone. Closed with no answer, it is
// asked again only once the person presses in the app.
import type { Session } from "@leafen/shared-web/authWire.generated";
import { asksNoLocation, followAppLocation, locationChanged, locationShut, type LocationKept, type LocationSaid } from "@leafen/shared-web/appLocation";
import { onFramePress } from "@leafen/shared-web/framePresses";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { openWindow } from "./appWindow";
import { askedTitle } from "./askedLine";
import { element } from "./parts";
import { withApp, wordsIn } from "./words";

type App = { slug: string; name: string };

const nameOf = (slug: string) => `platform:${slug}`;

/** Asks the person whether the app may know where they are; `keeps` keeps it. "" where they said nothing. */
async function askLocation(app: App, language: string, keeps: (yes: boolean) => Promise<boolean>, guest: boolean): Promise<LocationSaid> {
  const text = wordsIn(language, "location"), more = wordsIn(language, "allow");
  const problem = element("p", "", "problem");
  problem.setAttribute("role", "alert");
  let said: LocationSaid = "";
  const button = (label: string, yes: boolean) => {
    const made = element("button", label, yes ? "first" : undefined);
    made.type = "button";
    return made;
  };
  const allow = button(text.allow, true), decline = button(text.decline, false);
  await openWindow({ asked: true, language, label: withApp(text.title, app.name), name: { location: app.slug }, first: () => decline, draw: (over) => {
    const answer = async (yes: boolean) => {
      problem.textContent = "";
      allow.disabled = decline.disabled = true;
      if (await keeps(yes).catch(() => false)) {
        said = yes ? "yes" : "no";
        over.close(true);
        return;
      }
      problem.textContent = more.failed;
      allow.disabled = decline.disabled = false;
    };
    allow.addEventListener("click", () => void answer(true));
    decline.addEventListener("click", () => void answer(false));
    const acts = element("div", undefined, "acts");
    acts.append(allow, decline, problem);
    over.card.replaceChildren(askedTitle(text.title, app.name), element("p", text.body), element("p", guest ? text.visit : text.back, "muted"), acts);
  } });
  return said;
}

/** Asks once, and after it closed with no answer only as the person pressed in the app since. */
function askedOnce(frame: HTMLIFrameElement, ask: () => Promise<LocationSaid>): () => Promise<LocationSaid> {
  let rests = false;
  onFramePress((pressed) => { if (pressed === frame) rests = false; });
  return async () => {
    if (rests) return "";
    const said = await ask();
    rests = said === "";
    return said;
  };
}

/** Has the pages open here that read for the app look anew at what its person lets it know: they said otherwise. */
export const locationSaid = (slug: string) => locationChanged(nameOf(slug));

/** Keeps what the person said of an app: whether it was kept. */
async function keepLocation(slug: string, on: boolean, session: Session): Promise<boolean> {
  const response = await fetchSignedIn(`/a/${slug}/_/location`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ on }) }, session);
  return response.ok;
}

/** Answers what a person's app asks of where they are; one that isn't let ask (`asks`) is told so. */
export function followLocation(frame: HTMLIFrameElement, app: App, session: Session, language: () => string, asks: boolean, stands?: LocationKept["stands"]): void {
  if (!asks) return void followAppLocation(frame, "", asksNoLocation);
  const kept: LocationKept = {
    read: async () => {
      const response = await fetchSignedIn(`/a/${app.slug}/_/location`, {}, session);
      if (response.status >= 500 && response.status !== 503) throw new Error(`HTTP ${response.status}`);
      return response.ok ? ((await response.json()) as { let: LocationSaid }).let : undefined;
    },
    ask: askedOnce(frame, () => askLocation(app, language(), (yes) => keepLocation(app.slug, yes, session), false)),
    stands,
  };
  followAppLocation(frame, nameOf(app.slug), kept);
}

const guestKey = (slug: string) => `leafen:guest-location:${slug}`;

/** What a guest said of the app, and in which visit; a browser that keeps nothing for a site asks anew as the page opens again. */
function heldByGuest(slug: string): { visit: string; said: LocationSaid } | undefined {
  try {
    return (JSON.parse(sessionStorage.getItem(guestKey(slug)) ?? "null") as { visit: string; said: LocationSaid } | null) ?? undefined;
  } catch {
    return undefined;
  }
}

/** Answers what a guest's app asks of where they are: what they say stands while their visit does, in this tab. */
export function followGuestLocation(frame: HTMLIFrameElement, app: App, visit: () => string, language: string, asks: boolean, stands?: LocationKept["stands"]): void {
  if (!asks) return void followAppLocation(frame, "", asksNoLocation);
  let held = heldByGuest(app.slug);
  followAppLocation(frame, `guest:${app.slug}`, {
    read: async () => {
      const response = await fetch(`/a/${app.slug}/_/guest/location`, { headers: { "X-Leafen-Guest": visit() } });
      if (response.status >= 500 && response.status !== 503) throw new Error(`HTTP ${response.status}`);
      return response.ok ? (held?.visit === visit() ? held.said : "") : undefined;
    },
    ask: askedOnce(frame, () => askLocation(app, language, async (yes) => {
      held = { visit: visit(), said: yes ? "yes" : "no" };
      try {
        sessionStorage.setItem(guestKey(app.slug), JSON.stringify(held));
      } catch {
        // Kept while the page stands, then.
      }
      return true;
    }, true)),
    stands,
  });
}

/** Whether a guest said, in this tab's visit, that the app may not know where they are. */
export function guestDeclinedLocation(slug: string, visit: string): boolean {
  const held = heldByGuest(slug);
  return held?.visit === visit && held.said === "no";
}

/** The part of the manifest it is, as `can` and `explain` name it. */
export const locationPart = "device.geolocation";

/** What an app may do, its part for the location as this page finds it: whether it may ask at all, and how that stands. */
export const withLocation = <C extends object>(can: C, asks: boolean, stands: PermissionState): C =>
  locationPart in can ? { ...can, [locationPart]: asks && stands !== "denied" } : can;

/** How it stands before the app's screen asked anything: what the person said, and what the browser lets. */
export const locationStands = async (said: LocationSaid | undefined): Promise<PermissionState> => (said === "no" || await locationShut() ? "denied" : "prompt");
