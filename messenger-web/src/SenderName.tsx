// A message's sender as its line names them: their name — pressed, their
// profile; hovered a moment, their card —, in their own color in the compact
// theme (looks.css), and the VIP mark after it for one on the reader's VIP
// list: drawn as the list changes, in an open thread too.
import { useContext, type CSSProperties } from "react";

import * as I from "./icons";
import { nameColor } from "./nameColors";
import { PeopleContext } from "./usePeople";
import { useVips } from "./vips";

export function SenderName({ id, who }: { id?: string; who: string }) {
  const people = useContext(PeopleContext);
  const vip = useVips().ids.includes(id ?? "");
  const hue = id ? ({ "--sender-color": nameColor(id) } as CSSProperties) : undefined;
  const name = !id || !people.open ? (
    <span className="m-sender" style={hue}>{who}</span>
  ) : (
    <button
      type="button" style={hue}
      className="m-sender m-sender-button" data-person={id}
      onClick={() => people.open?.(id)}
      onMouseEnter={(event) => people.hover?.(id, event.currentTarget.getBoundingClientRect())}
      onMouseLeave={() => people.hover?.(null)}
    >
      {who}
    </button>
  );
  if (!vip) return name;
  return (
    <>
      {name}
      <span className="m-sender-vip" role="img" aria-label="VIP"><I.Vip size={18} filled /></span>
    </>
  );
}
