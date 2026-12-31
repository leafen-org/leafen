// What stands of an app while its screen is open, as the server tells it: the
// package installed (newVersion.ts), and what its person lets it do. They let
// it and take it back whenever they like, in this page's own window, in
// another of Leafen's screens or on another device, and its screen heard of it
// only as its next action was refused. Now it is told anew where it is, with
// `allowed` as its worker is told it, and whether they have its notices on:
// their own word on this app alone, and nothing of who else let it what.
//
// Said in this browser, it is read at once (shared-web appLets.ts); said
// elsewhere, as the tab shows again or within the minute it shows, by
// whichever screen of the app in the browser looks first (followServed).
import { appLetsChanged, onAppLetsChanged } from "@leafen/shared-web/appLets";
import type { Session } from "@leafen/shared-web/authWire.generated";
import { followServed } from "@leafen/shared-web/newVersion";
import { serverScopedName } from "@leafen/shared-web/serverOrigin";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import type { Asking } from "./allow";
import type { Held } from "./uses";

type Info = Partial<Asking> & { digest?: unknown; can?: Record<string, boolean>; shut?: string[] };

let asking: Promise<Info | undefined> | undefined;

/** The app's info as it stands now; what looks for it at the same moment asks once. undefined where it doesn't come, or refuses. */
export function infoNow(slug: string, session: Session): Promise<Info | undefined> {
  const mine = asking ??= fetchSignedIn(`/a/${slug}/_/info`, {}, session)
    .then(async (response) => (response.ok ? ((await response.json()) as Info) : undefined))
    .finally(() => { if (asking === mine) asking = undefined; });
  return mine;
}

/** Reads what the server's administrator lets the app anew, into what its screen is told of (`can`) and what the line over it says (`shut`). */
export async function givenNow(app: { slug: string; can: object; shut?: string[] }, session: Session): Promise<void> {
  asking = undefined;
  const now = await infoNow(app.slug, session);
  if (now?.can) Object.assign(app, { can: now.can, shut: now.shut });
}

type Lets = { allowed: boolean; held: Held; outgrown: boolean; notices?: boolean };

const letsOf = (app: Info): Lets => ({ allowed: app.allowed === true, held: app.held ?? {}, outgrown: app.outgrown === true,
  ...(app.notices?.sends ? { notices: app.notices.on } : {}) });

/** One line for the same, in whatever order it came. */
const lineOf = ({ held, ...rest }: Lets) =>
  JSON.stringify({ ...rest, held: Object.fromEntries(Object.entries(held).sort(([one], [other]) => (one < other ? -1 : 1))) });

/** What an app's screen is told of what its person lets it do: `allowed` where it uses other services, `notices` where it sends them. */
export const letsSaid = (app: Asking) => ({ ...(app.uses.length > 0 ? { allowed: app.held ?? {} } : {}), ...(app.notices?.sends ? { notices: app.notices.on } : {}) });

/** Keeps `app` as its person lets it, calling `changed` as that changes, with whether they had let it all it asks. */
export function followLets(app: Asking, session: Session, changed: (had: boolean) => void): void {
  const follow = (stands: Lets) => {
    followServed({
      key: serverScopedName(`leafen:app-lets:${app.slug}:${session.user.id}`),
      drawn: lineOf(stands),
      read: () => infoNow(app.slug, session).then((info) => info && lineOf(letsOf(info))),
      // Said just now, an answer on its way may be from before it.
      also: (look) => onAppLetsChanged([app.slug, `app:${app.id ?? ""}`], () => {
        asking = undefined;
        look();
      }),
    }, (line) => {
      const now = JSON.parse(line) as Lets;
      Object.assign(app, { allowed: now.allowed, held: now.held, outgrown: now.outgrown });
      if (app.notices && now.notices !== undefined) app.notices.on = now.notices;
      changed(stands.allowed);
      follow(now);
    });
  };
  follow(letsOf(app));
}

/** Says that the person let this app something, or took it back, here. */
export const letsChanged = (app: Asking) => appLetsChanged(app.slug);
