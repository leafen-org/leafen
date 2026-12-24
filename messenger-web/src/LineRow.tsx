// A line the messenger wrote in a conversation (SystemLine.tsx), one to point
// at as a message is: under the pointer or with the keys on it, its reactions,
// and a ⋮ that copies its link and deletes it; ↑↓ to the row before or after,
// R react, L copy its link, Delete delete it. A huddle's opens its thread too,
// and is followed as any thread, not deleted.
import { useState, type KeyboardEvent, type ReactNode } from "react";

import { letterKey } from "./keyboardLayout";
import type { MessageActions, ShownMessage } from "./Message";
import { MessageCard } from "./MessageCard";
import { menuAsked, stepRow } from "./messageRows";
import { useHold } from "./phone";
import { focusThread, Tools, type Asked, type Offered } from "./MessageTools";
import { Reactions } from "./Reactions";
import { when } from "./Message";
import type { Words } from "./words";

const LINE: Offered = { tools: ["react"], rows: ["copy-link", "delete"] };
export const HUDDLE: Offered = { tools: ["react", "reply"], rows: ["reply", "copy-link", "follow", "code-channel"] };

export function LineRow(props: {
  t: Words;
  language: string;
  names: Record<string, string>;
  message: ShownMessage;
  // Those the line says together, all of them deleted with it.
  all?: ShownMessage[];
  // What it has of a message's tools.
  offers?: Offered;
  actions?: MessageActions;
  className: string;
  // How it looks in the window that asks before it is deleted: its mark and its words.
  mark?: ReactNode;
  said?: ReactNode;
  // What it shows, its reactions put where they stand.
  children: (reactions: ReactNode) => ReactNode;
}) {
  const { t, message, actions, offers = LINE } = props;
  const [asked, setAsked] = useState<Asked>(null);
  const held = useHold(() => setAsked("menu"));
  if (!actions?.onCopyLink) return <div className={props.className} role="listitem" data-ts={message.ts}>{props.children(null)}</div>;
  const own: MessageActions = { ...actions, onDelete: () => (props.all ?? [message]).forEach((one) => actions.onDelete(one.ts)) };
  const deletes = offers.rows?.includes("delete");
  const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (event.target !== event.currentTarget || event.metaKey || event.ctrlKey || event.altKey) return;
    const key = letterKey(event), row = event.currentTarget;
    const run = event.key === "ArrowUp" ? () => stepRow(row, -1)
      : event.key === "ArrowDown" ? () => stepRow(row, 1)
      : key === "r" ? () => setAsked("react")
      : key === "l" ? () => actions.onCopyLink?.(message.ts)
      : key === "t" && offers.tools.includes("reply") && actions.onThread ? () => (actions.onThread?.(message.ts), focusThread(message.ts))
      : deletes && (event.key === "Delete" || event.key === "Backspace") ? () => setAsked("delete")
      : null;
    if (run) (event.preventDefault(), run());
  };
  const first = props.all?.[0] ?? message;
  const card = props.said && (
    <MessageCard t={t} language={props.language} name={props.names[first.user] || first.name} at={when(message.ts)} message={message}
      names={props.names} me={actions.me} mark={props.mark} said={props.said} />
  );
  return (
    <div className={`${props.className} m-line-row`} role="listitem" tabIndex={-1} data-ts={message.ts} onKeyDown={onKeyDown} {...held}
      onContextMenu={(event) => {
        const at = menuAsked(event);
        if (at) setAsked(at);
      }}>
      {props.children(<Reactions t={t} message={message} actions={actions} onMore={(by) => setAsked({ react: by.getBoundingClientRect() })} />)}
      <Tools t={t} language={props.language} message={message} actions={own} offers={offers} card={card} onEdit={() => undefined} asked={asked} onAsked={() => setAsked(null)} />
    </div>
  );
}
