// The ⋮ at a thread's head: its link copied, the thread opened in the split
// view (not from there), a huddle begun in it — the huddle's one way, as a
// past huddle's ⋮ in the Huddles view goes —, a code channel made from it,
// and its replies heard of or not.
import { useContext, useState } from "react";

import { CodeChannelNew } from "./CodeChannelNew";
import type { Conversation } from "./Frame";
import { useGuest } from "./guest";
import { useHuddles } from "./huddle/Huddles";
import * as I from "./icons";
import { KitPlaceContext } from "./kit/screen";
import { broadcast } from "./liveBus";
import { MenuParts } from "./MenuParts";
import type { MessageActions, ShownMessage } from "./Message";
import { FollowItem } from "./MessageTools";
import { IconButton } from "./ui";
import { Under } from "./Under";
import type { Words } from "./words";

export function ThreadHeadMenu(props: {
  t: Words; language: string; current: Conversation; parent: ShownMessage; actions: MessageActions; names: Record<string, string>; onSplit?: () => void;
}) {
  const { t, current, parent, actions } = props;
  const [open, setOpen] = useState(false);
  const [coding, setCoding] = useState(false);
  const apps = useContext(KitPlaceContext);
  const guest = useGuest();
  const huddles = useHuddles().placeOf(current.id);
  const archived = current.kind === "channel" && Boolean(current.archived);
  const close = () => setOpen(false);
  return (
    <span className="m-menu-holder">
      <IconButton label={t("moreActions")} onClick={() => setOpen(!open)}>
        <I.Kebab size={18} />
      </IconButton>
      {open && (
        <Under label={t("moreActions")} onClose={close}>
          <MenuParts t={t} menu="thread" rows={{
            "copy-link": actions.onCopyLink && (
              <button type="button" role="menuitem" onClick={() => (close(), actions.onCopyLink?.(parent.ts))}>
                <span>{t("copyLink")}</span>
                <kbd>L</kbd>
              </button>
            ),
            split: props.onSplit && (
              <button type="button" role="menuitem" onClick={() => (close(), props.onSplit?.())}>
                <I.SidePane size={18} />
                <span>{t("openInSplit")}</span>
              </button>
            ),
            call: huddles?.able && !archived && (
              <button type="button" role="menuitem" onClick={() => (close(), broadcast({ type: "open_huddle", channel: current.id, thread: parent.ts }))}>
                <span>{t("huddleStartInThread")}</span>
              </button>
            ),
            "code-channel": !guest && apps?.channel && !archived && (
              <button type="button" role="menuitem" onClick={() => (close(), setCoding(true))}>
                <I.Code size={18} />
                <span>{t("codeChannelFromThread")}</span>
              </button>
            ),
            follow: <FollowItem t={t} channel={current.id} ts={parent.ts} onClose={close} follow="threadFollowNew" plain />,
          }} />
        </Under>
      )}
      {coding && apps && <CodeChannelNew t={t} language={props.language} message={parent} channel={apps.channel} me={actions.me} names={props.names} onClose={() => setCoding(false)} />}
    </span>
  );
}
