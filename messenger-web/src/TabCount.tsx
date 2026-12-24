// A tab's word with how many it holds: the count in a lighter hand than the
// word, wherever the language puts it.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";

import type { Words } from "./words";

export function TabCount({ t, word, count }: { t: Words; word: "membersTab" | "channelsTab"; count: number }) {
  return <span className="m-tab-counted">{sentencePlaces({ count: <span>{count}</span> }, (at) => t(word, at))}</span>;
}
