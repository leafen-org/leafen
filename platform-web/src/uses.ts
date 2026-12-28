// What an app uses of the server's services as the person at it, as the
// screens say it: to the administrator before they install it, and to each
// person as they let it.
import { askedPieces, askedText, type AskedLine, type AskedWords } from "@leafen/shared-web/askedWords";
import { element, ownWords } from "./parts";
import { wordsIn } from "./words";

/**
 * says is what the service says letting an app do that much there means, in Korean or English, and saysMeans the
 * same by its meaning; why is what the app says of why it uses the service and how, in the reader's language. For an action of another app's, app is that app,
 * title what the action is called, and final says that what it changes can't be undone.
 */
export type Use = { service: string; title: string; may: "read" | "change"; here: boolean; says?: string; saysMeans?: AskedLine; why?: string;
  app?: { id: string; name: string }; final?: boolean };
/** What a person let an app do, by what it uses. */
export type Held = Record<string, "read" | "change">;

/** Whether a person let an app do all it asks in one of what it uses. */
export const lets = (held: Held, use: Use) => held[use.service] === "change" || held[use.service] === use.may;

type Drawn = { held?: Held; words?: AskedWords | null; cut?: { label: string; run: (app: string, button: HTMLButtonElement) => void } };

/**
 * What an app uses, a line each: the services, then the other apps, each with
 * what it does there. `held`, where only some of it is let, marks what isn't;
 * `cut` puts a button at each other app it works in. `words` are those the
 * services' lines are said in (readAskedWords).
 */
export function useLines(uses: Use[], language: string, { held, cut, words = null }: Drawn = {}): HTMLElement {
  const text: Record<string, string> = wordsIn(language, "uses");
  const list = element("ul", undefined, "uses");
  const others = new Map<string, Use[]>();
  for (const use of uses) {
    if (use.app) {
      others.set(use.app.id, [...(others.get(use.app.id) ?? []), use]);
      continue;
    }
    const line = element("li");
    line.append(element("strong", text[`services.${use.service}`] ?? use.title), element("span", text[`${use.may}.${use.service}`] ?? text[use.may]));
    if (!use.here) line.append(element("span", text.gone, "muted"));
    if (held && !lets(held, use)) line.append(element("span", text.off, "tag"));
    if (use.why) line.append(ownWords(element("p", use.why, "why")));
    const said = askedPieces(use.saysMeans, words);
    if (said || use.says) line.append(element("p", said ? askedText(said) : use.says, "says"));
    list.append(line);
  }
  for (const [id, actions] of others) {
    const line = element("li"), whole = !held || actions.every((use) => lets(held, use));
    line.dataset.app = id;
    line.append(element("strong", actions[0]?.app?.name ?? id), element("span", text[actions.some((use) => use.may === "change") ? "change" : "read"]));
    if (!whole) line.append(element("span", text.off, "tag"));
    else if (cut) {
      const button = element("button", cut.label, "cut");
      button.type = "button";
      button.addEventListener("click", () => cut.run(id, button));
      line.append(button);
    }
    if (actions[0]?.why) line.append(ownWords(element("p", actions[0].why, "why")));
    line.append(ownWords(element("p", actions.map((use) => use.title).join(" · "), "says")));
    if (actions.some((use) => use.final)) line.append(element("p", text.final, "problem"));
    list.append(line);
  }
  return list;
}
