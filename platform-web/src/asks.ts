// What an app does only with its person's yes each time — deleting for good,
// sharing, publishing — is asked here, on the platform's own page over the
// app's screen, in the person's language, by what the server says each line
// means (shared-web askedWords.ts): what it does, to what, whom it opens
// something to. A yes makes that one request; the app hears what
// came of it, or that they said no.
import { askedQuestion, readAskedWords, type AskedQuestion } from "@leafen/shared-web/askedWords";
import type { Session } from "@leafen/shared-web/authWire.generated";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { saidYes } from "./appPress";
import { openWindow } from "./appWindow";
import { askedLine, askedTitle } from "./askedLine";
import { element, ownWords, unsaid } from "./parts";
import { withApp, wordsIn } from "./words";

type Question = AskedQuestion & { sent?: string[]; final?: boolean; language: string };
export type Ask = { id: string; question: Question; seen: string };
/** What the app's screen is told once its person answered. */
export type Answered = { id: string; allowed: boolean; answer?: unknown };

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
  fold.append(element("summary", label), ...sent.map((line) => ownWords(element("code", line, "sent"))));
  return fold;
}

async function show(app: { slug: string; name: string }, first: Ask, session: Session, language: string, told: (answered: Answered) => void): Promise<void> {
  const text = wordsIn(language, "asks");
  const words = await readAskedWords(language);
  let ask = first;
  const said = element("p", "", "problem");
  said.setAttribute("role", "alert");
  const allow = element("button", text.allow, "first");
  const decline = element("button", text.decline);
  const close = element("button", text.close);
  allow.type = decline.type = close.type = "button";
  const acts = element("div", undefined, "acts");
  acts.append(allow, decline);
  // Closed unanswered, it goes on waiting, and shows again as the app opens.
  await openWindow({ asked: true, language, label: withApp(text.title, app.name), name: { ask: ask.id }, first: () => (decline.isConnected ? decline : close), draw: (over) => {
    const draw = () => {
      const { sent, final, language: written } = ask.question;
      const { does, details, effect } = askedQuestion(ask.question, words);
      const list = element("ul", undefined, "uses");
      list.append(...details.map((line) => askedLine("li", line, written)));
      over.card.replaceChildren(askedTitle(text.title, app.name), askedLine("strong", does, written), list, ...(effect ? [askedLine("p", effect, written)] : []),
        element("p", final ? text.final : text.once, final ? "problem" : "muted"), ...(sent?.length ? [sentLines(text.sent, sent)] : []), said, acts);
      allow.disabled = decline.disabled = false;
    };
    const ended = (line: string) => {
      said.textContent = line;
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
        over.shown();
        return;
      }
      if (!body.ok) {
        ended(body.error === "ask_gone" ? text.gone : unsaid(body.error ?? "", text.failed));
        return;
      }
      quiet = body.quiet === true;
      if (yes) saidYes();
      told({ id: ask.id, allowed: yes, ...(body.answer ? { answer: body.answer } : {}) });
      if (yes && (body.answer?.status ?? 0) >= 400) ended(text.failed);
      else over.close(true);
    };
    allow.addEventListener("click", () => void answer(true));
    decline.addEventListener("click", () => void answer(false));
    close.addEventListener("click", () => over.close(true));
    draw();
  } });
}

/** Shows what an app left waiting before, as it opens. */
export async function askWaiting(app: { slug: string; name: string }, session: Session, language: string, told: (answered: Answered) => void): Promise<void> {
  // Read by now, a question asked later shows at once.
  void readAskedWords(language);
  const response = await fetchSignedIn(`/a/${app.slug}/_/asks`, {}, session);
  if (response.ok) askPerson(app, ((await response.json()) as { asks: Ask[] }).asks, session, language, told);
}
