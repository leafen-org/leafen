// The page of an app that isn't given to the person who opened its address:
// it says so, and has them ask the server's administrators for it, by a press
// of theirs (internal/platform/use_asks.go). Who asks is whom the server knows
// is signed in; asked already, or told no lately, it says that instead. The
// page never says the app's name, which the person wasn't told.
import type { Session } from "@leafen/shared-web/authWire.generated";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { element, Refused, refusalOf, unsaid } from "./parts";
import { wordsIn } from "./words";

/** What the person may do of an app that isn't theirs, as the server says with its refusal. */
type May = "ask" | "asked" | "declined" | undefined;

/** Draws that the app isn't theirs (`said`), with what they may do of it. */
export async function askToUse(place: HTMLElement, slug: string, session: Session, language: string, said: string): Promise<void> {
  const text = wordsIn(language, "needs"), use = wordsIn(language, "useAsk");
  const line = element("div", undefined, "failure");
  line.setAttribute("role", "alert");
  line.append(element("p", said));
  place.replaceChildren(line);
  const read = await fetchSignedIn(`/a/${slug}/_/info`, {}, session).catch(() => undefined);
  // Given to them meanwhile: the page opens the app.
  if (read?.ok) return window.location.reload();
  const { may } = ((await read?.json().catch(() => ({}))) ?? {}) as { may?: May };
  const stands = (words: string) => {
    const told = element("p", words, "muted");
    told.setAttribute("role", "status");
    told.dataset.useAsk = "told";
    line.append(told);
    return told;
  };
  if (may === "asked") stands(text.waiting);
  else if (may === "declined") stands(use.declined);
  if (may !== "ask") return;
  const button = element("button", text.ask, "first"), problem = element("p", "", "problem");
  button.type = "button";
  button.dataset.useAsk = "ask";
  problem.setAttribute("role", "alert");
  button.addEventListener("click", async () => {
    problem.textContent = "";
    button.disabled = true;
    try {
      const response = await fetchSignedIn(`/a/${slug}/_/use/ask`, { method: "POST" }, session);
      if (!response.ok) throw await refusalOf(response);
      if (((await response.json()) as { given?: boolean }).given) return window.location.reload();
      button.remove();
      const told = stands(text.asked);
      told.tabIndex = -1;
      told.focus();
    } catch (error) {
      problem.textContent = !(error instanceof Refused) ? text.unreachable : error.code === "ask_declined" ? use.declined : unsaid(error.code, text.failed);
      button.disabled = false;
    }
  });
  line.append(button, problem);
}
