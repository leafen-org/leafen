// The workspace's channel prefixes as a channel is named, as Slack's: the
// ones the name so far begins, over what is under the field, Enter taking the
// first. A press beside the list only closes it — the step's button too,
// which goes on with the name as typed at the next press.
import { useEffect, useState } from "react";

import { callMethod, list } from "./api";
import { Catch } from "./Under";

export type Prefix = { prefix: string; description: string; added_by?: string };

/** The workspace's channel prefixes, read once. */
export function usePrefixes(): Prefix[] {
  const [prefixes, setPrefixes] = useState<Prefix[]>([]);
  useEffect(() => {
    // quiet: a channel is named as any other until the prefixes are read.
    void callMethod("team.channelPrefixes.list").then((answer) => answer.ok && setPrefixes(list<Prefix>(answer, "prefixes") ?? []));
  }, []);
  return prefixes;
}

/** The prefixes a name typed so far could be the start of. */
export function prefixHints(prefixes: Prefix[], name: string): Prefix[] {
  const typed = name.toLowerCase();
  if (!typed || typed.includes("-")) return [];
  return prefixes.filter((one) => one.prefix.toLowerCase().startsWith(typed));
}

export function PrefixHints({ hints, onPick, onClose }: { hints: Prefix[]; onPick: (prefix: string) => void; onClose: () => void }) {
  if (hints.length === 0) return null;
  return (
    <>
    <Catch onClose={onClose} keepFocus />
      <ul className="m-prefix-hints" role="listbox">
        {hints.map((one, at) => (
          <li key={one.prefix} role="option" aria-selected={at === 0}>
            <button type="button" onMouseDown={(event) => event.preventDefault()} onClick={() => onPick(one.prefix)}>
              <strong>{one.prefix}</strong>
              {one.description && <span> - {one.description}</span>}
              {at === 0 && <kbd>Enter</kbd>}
            </button>
          </li>
        ))}
      </ul>
    </>
  );
}
