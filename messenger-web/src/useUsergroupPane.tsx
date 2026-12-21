// Which user group is open beside the conversation (a mention pressed, a
// row of the directory), and the window that makes one.
import { useState, type ReactNode } from "react";

import type { Channel } from "./Frame";
import { useLive } from "./liveBus";
import { UsergroupDialog, UsergroupPane } from "./UsergroupPane";
import type { Words } from "./words";

export function useUsergroupPane(o: {
  t: Words;
  me: string;
  names: Record<string, string>;
  channels: Channel[];
  onOpen: () => void;
  onOpenChannel: (id: string) => void;
  onCopy: (text: string, said: string) => void;
  say: (text: string) => void;
}) {
  const [open, setOpen] = useState<string | null>(null);
  const [making, setMaking] = useState(false);
  const show = (id: string) => {
    o.onOpen();
    setOpen(id);
  };
  useLive((event) => {
    if (event.type === "open_usergroup" && typeof event.usergroup === "string") show(event.usergroup);
    if (event.type === "create_usergroup") setMaking(true);
  });
  const shown = { t: o.t, me: o.me, names: o.names, channels: o.channels };
  const pane: ReactNode = open ? (
    <UsergroupPane key={open} {...shown} id={open} onClose={() => setOpen(null)} onOpenChannel={o.onOpenChannel} onCopy={o.onCopy} />
  ) : undefined;
  const layer: ReactNode = making && (
    <UsergroupDialog
      {...shown}
      onClose={() => setMaking(false)}
      onMade={(group) => {
        o.say(o.t("usergroupCreated"));
        show(group.id);
      }}
    />
  );
  return { pane, layer, at: open, open: show, close: () => setOpen(null) };
}
