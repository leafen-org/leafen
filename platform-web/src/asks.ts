// What an app does only with its person's yes each time — deleting for good,
// sharing, publishing — is asked here, on the platform's own page over the
// app's screen, in the words the server gives: what it does, to what, whom
// it opens something to. A yes makes that one request; the app hears what
// came of it, or that they said no.
import type { Session } from "@leafen/shared-web/authWire.generated";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { element, unsaid } from "./parts";
import { withApp, wordsIn } from "./words";

type Question = { does: string; details?: string[]; sent?: string[]; effect?: string; final?: boolean; language: string };
export type Ask = { id: string; question: Question; seen: string };
/** What the app's screen is told once its person answered. */
export type Answered = { id: string; allowed: boolean; answer?: unknown };

/** How long the answers wait once a question shows, so a press meant for the app never lands on one. */
const settle = 600;

let queue: Promise<void> = Promise.resolve();
// Those shown or about to be: one asked for again meanwhile isn't shown twice.
const standing = new Set<string>();
// Declined often enough that the app asks no more for now: what else waited was let go.
let quiet = false;

/** Shows what waits, one after another, and tells what was answered. */
export function askPerson(app: { slug: string; name: string }, asks: Ask[], session: Session, language: string, told: (answered: Answered) => void): void {
  for (const ask of asks) {
    if (standing.has(ask.id)) continue;
    // One that reached the person at all is asked: the server has let the app ask again.
    quiet = false;
    standing.add(ask.id);
    queue = queue.then(() => (quiet ? undefined : show(app, ask, session, language, told))).catch(() => undefined).then(() => { standing.delete(ask.id); });
  }
}

/** What else the request sends, as it is sent, folded under a line of its own. */
function sentLines(label: string, sent: string[]): HTMLElement {
  const fold = element("details");
  fold.append(element("summary", label), ...sent.map((line) => element("code", line, "sent")));
  return fold;
}

function show(app: { slug: string; name: string }, first: Ask, session: Session, language: string, told: (answered: Answered) => void): Promise<void> {
  const text = wordsIn(language, "asks");
  let ask = first;
  const card = element("dialog", undefined, "card window");
  card.dataset.ask = ask.id;
  card.setAttribute("aria-label", withApp(text.title, app.name));
  const said = element("p", "", "problem");
  said.setAttribute("role", "alert");
  const allow = element("button", text.allow, "first");
  const decline = element("button", text.decline);
  allow.type = decline.type = "button";
  const acts = element("div", undefined, "acts");
  acts.append(allow, decline);
  const draw = () => {
    const { does, details, sent, effect, final } = ask.question;
    const list = element("ul", undefined, "uses");
    for (const line of details ?? []) list.append(element("li", line));
    card.replaceChildren(element("h2", withApp(text.title, app.name)), element("strong", does), list, ...(effect ? [element("p", effect)] : []),
      element("p", final ? text.final : text.once, final ? "problem" : "muted"), ...(sent?.length ? [sentLines(text.sent, sent)] : []), said, acts);
    allow.disabled = decline.disabled = true;
    window.setTimeout(() => { allow.disabled = decline.disabled = false; decline.focus(); }, settle);
  };
  const ended = (line: string) => {
    said.textContent = line;
    const close = element("button", text.close);
    close.type = "button";
    close.addEventListener("click", () => card.close());
    acts.replaceChildren(close);
    close.focus();
  };
  const answer = async (yes: boolean) => {
    said.textContent = "";
    allow.disabled = decline.disabled = true;
    let body: { ok: boolean; error?: string; message?: string; ask?: Ask; answer?: { status: number }; quiet?: boolean };
    try {
      const response = await fetchSignedIn(`/a/${app.slug}/_/asks/${ask.id}`, {
        method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ allow: yes, seen: ask.seen }),
      }, session);
      body = (await response.json()) as typeof body;
    } catch {
      ended(text.unreachable);
      return;
    }
    if (body.ask) {
      ask = body.ask;
      draw();
      said.textContent = text.changed;
      return;
    }
    if (!body.ok) {
      ended(body.error === "ask_gone" ? text.gone : unsaid(body.error ?? "", text.failed));
      return;
    }
    quiet = body.quiet === true;
    told({ id: ask.id, allowed: yes, ...(body.answer ? { answer: body.answer } : {}) });
    if (yes && (body.answer?.status ?? 0) >= 400) ended(text.failed);
    else card.close();
  };
  allow.addEventListener("click", () => void answer(true));
  decline.addEventListener("click", () => void answer(false));
  return new Promise((done) => {
    // Closed unanswered, it goes on waiting, and shows again as the app opens.
    card.addEventListener("close", () => { card.remove(); done(); });
    document.body.append(card);
    draw();
    card.showModal();
  });
}

/** Shows what an app left waiting before, as it opens. */
export async function askWaiting(app: { slug: string; name: string }, session: Session, language: string, told: (answered: Answered) => void): Promise<void> {
  const response = await fetchSignedIn(`/a/${app.slug}/_/asks`, {}, session);
  if (response.ok) askPerson(app, ((await response.json()) as { asks: Ask[] }).asks, session, language, told);
}
