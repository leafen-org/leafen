// What stands in a list's line where a value will: an empty cell's mark, and
// the name of an item being made.
import * as I from "../icons";
import type { Words } from "../words";
import { KINDS, kindOf } from "./fieldKinds";
import { HOLDS, type Column } from "./model";

/** What an empty cell shows, faint: the kind of value it waits for. */
export function BlankMark({ column }: { column: Column }) {
  const Mark = HOLDS[column.type] === "user" ? I.Person : KINDS.find(([kind]) => kind === kindOf(column))?.[2];
  return Mark && HOLDS[column.type] ? <span className="m-cell-mark"><Mark size={16} /></span> : null;
}

/** The new item's name while the server makes it: Enter goes on to the
 * next, Esc leaves it unnamed, and leaving it keeps what was typed. */
export function NewItem({ t, typed, onType, onEnd }: { t: Words; typed: string; onType: (typed: string) => void; onEnd: (ended: "next" | "kept" | "dropped") => void }) {
  return (
    <input
      autoFocus
      className="m-list-new"
      aria-label={t("untitledItem")}
      placeholder={t("untitledItem")}
      value={typed}
      onChange={(event) => onType(event.target.value)}
      onBlur={() => onEnd("kept")}
      onKeyDown={(event) => {
        event.stopPropagation();
        if (event.nativeEvent.isComposing) return;
        if (event.key === "Enter") (event.preventDefault(), onEnd("next"));
        else if (event.key === "Escape") onEnd("dropped");
      }}
    />
  );
}
