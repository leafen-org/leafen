// Whom an app lets in with no account, in the window of its management
// (manage.ts): whether they come in, what they may do and how much they may
// put in its files, as Server admin › Apps says it. All of it is the server's
// administrators' to change.
import { listed } from "@leafen/shared-web/sentenceGap";
import { part, sizeOf, type Managing } from "./manage";
import { element, ownWords } from "./parts";
import { withNames } from "./words";

export function guestsSection({ app, language, text }: Managing): HTMLElement[] {
  const { guests } = app;
  if (!guests) return [];
  const { acts, files } = guests;
  const named = (which: typeof acts) => listed(which.map((act) => act.name), language);
  const said: [string, string][] = !guests.on ? [[text.guestsOffCan, named(acts)]]
    : guests.address ? [[text.guestsAnyone, named(acts.filter((act) => act.address))], [text.guestsLinked, named(acts.filter((act) => !act.address))]]
      : [[text.guestsCan, named(acts)]];
  const size = (megabytes: number) => sizeOf(megabytes * 1024 * 1024, language);
  return [part("guests", text.guests, element("p", guests.on ? guests.address ? text.guestsByAddress : text.guestsByLink : text.guestsOff),
    ...said.filter(([, names]) => names).map(([line, names]) => ownWords(element("p", withNames(line, { names })))),
    ...(files ? [element("p", withNames(guests.on ? text.guestsFiles : text.guestsOffFiles, { size: size(files.each), total: size(files.all) }))] : []),
    element("p", text.guestsWhose, "muted"))];
}
