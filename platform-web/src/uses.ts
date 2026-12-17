// What an app uses of the server's services as the person at it, as the
// screens say it: to the administrator before they install it, and to each
// person as they let it.
import { element } from "./parts";
import { wordsIn } from "./words";

/**
 * says is what the service says letting an app do that much there means, and why what the app says of why it
 * uses the service and how, each in the reader's language.
 */
export type Use = { service: string; title: string; may: "read" | "change"; here: boolean; says?: string; why?: string };

/** The services an app uses, a line each; was is what it used before, to mark what is new. */
export function useLines(uses: Use[], language: string, was?: Use[]): HTMLElement {
  const text: Record<string, string> = wordsIn(language, "uses");
  const list = element("ul", undefined, "uses");
  for (const use of uses) {
    const line = element("li");
    line.append(element("strong", text[`services.${use.service}`] ?? use.title), element("span", text[use.may]));
    if (!use.here) line.append(element("span", text.gone, "muted"));
    if (was && !was.some((each) => each.service === use.service && (each.may === use.may || each.may === "change"))) {
      line.append(element("span", text.fresh, "tag"));
    }
    if (use.why) line.append(element("p", use.why, "why"));
    if (use.says) line.append(element("p", use.says, "says"));
    list.append(line);
  }
  return list;
}
