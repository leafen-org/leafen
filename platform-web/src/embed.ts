// An app's screen on another website's page (/a/<slug>/_/embed), which a
// server's administrator named for it (internal/platform/embed_sites.go): a
// booking on a shop's homepage. Whoever has that page open is a guest here,
// someone signed in to this server too, whose browser would show their
// sign-in to a page of the same company's domain: the page around could lay
// their screen under its own and have it pressed. So this page reads no
// sign-in, has no way to one, and goes on with a visit begun on such a page
// alone, never with one this tab began by an invite link or at the app's own
// address. It says nothing to the page around it.
import { serverPath } from "@leafen/shared-web/serverOrigin";
import { askVisit, draw, guestLanguage, keptVisit, type Opened } from "./guest";
import { unansweredLine } from "./opening";
import { failureLine } from "./parts";
import { awayLine, followAsGuest } from "./serverBand";
import { wordsIn } from "./words";

/** Whether this page is one another website holds. */
export const embedPage = /^\/a\/[^/]+\/_\/embed$/u.test(window.location.pathname);

/** The website whose page this one is in, by its origin, "" where the browser says none: the server lets it begin a visit only there. */
function siteAround(): string {
  const around = window.location.ancestorOrigins?.[0];
  if (around) return around;
  try {
    return document.referrer ? new URL(document.referrer).origin : "";
  } catch {
    return "";
  }
}

/** Opens the app for whoever is on the website's page; the address opened by itself is the app's own. */
export async function openEmbedded(slug: string): Promise<void> {
  if (window.parent === window) {
    window.location.replace(serverPath(`/a/${slug}/`));
    return;
  }
  const place = document.getElementById("place") as HTMLElement;
  const language = await guestLanguage();
  const text = wordsIn(language, "guest"), again = wordsIn(language, "main").again;
  const kept = keptVisit(slug, "embed"), site = siteAround();
  const visit = async (): Promise<Opened | Response> => {
    const response = await askVisit(slug, "visit", kept.read(), { embed: site });
    if (!response.ok) return response;
    const opened = (await response.json()) as Opened;
    kept.keep(opened.session);
    return opened;
  };
  const open = async (): Promise<void> => {
    // With no website to name, the server would take it for the app's own page.
    const came = site ? await visit().catch(() => undefined) : new Response(null, { status: 404 });
    if (came && !(came instanceof Response)) {
      draw(slug, place, came, language, undefined, async () => {
        const next = await visit().catch(() => undefined);
        return next instanceof Response ? undefined : next;
      });
      followAsGuest(language, {});
      return;
    }
    if (came?.status === 404) {
      place.replaceChildren(failureLine(text.notOnSite));
      return;
    }
    const busy = came?.status === 429 || came?.status === 503;
    const away = came?.status === 503 ? await awayLine(language, {}, () => void open()) : undefined;
    place.replaceChildren(away ?? (busy ? failureLine(text.busy, { label: again, run: () => void open() }) : unansweredLine(text.unreachable, again, () => void open())));
  };
  await open();
}
