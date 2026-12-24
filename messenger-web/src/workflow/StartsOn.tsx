// What starts a workflow that isn't started from its link, as the line under
// its name says it, before what it says of itself: in the lists, on its card.
import * as I from "../icons";
import type { Word, Words } from "../words";

const STARTS_ON: Record<string, [Word, typeof I.Workflow]> = {
  joined: ["wfStartsOnJoin", I.PersonPlus], list_item: ["wfStartsOnList", I.ListTable], reaction: ["wfStartsOnReaction", I.Smile],
  schedule: ["wfStartsOnSchedule", I.Clock], keyword: ["wfStartsOnKeyword", I.Thread], webhook: ["wfStartsOnWebhook", I.LinkIcon],
};

/** Whether something other than a press of its link starts it. */
export const startsItself = (trigger?: string) => Boolean(trigger && STARTS_ON[trigger]);

/** The line: its sign and words, nothing for one started from its link. then: what is said after it. */
export function StartsOn(props: { t: Words; trigger?: string; then?: string }) {
  const starts = STARTS_ON[props.trigger ?? ""];
  if (!starts) return <>{props.then}</>;
  const [word, Mark] = starts;
  return <><Mark size={12} /> {props.t(word)}{props.then && ` · ${props.then}`}</>;
}
