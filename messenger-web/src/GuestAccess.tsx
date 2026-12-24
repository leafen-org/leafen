// Whether guests come into a channel, a line of its settings in an
// organization of several workspaces: said with a mark, and turned off or on
// after a window says what it means — those there go. Where some couldn't be
// taken out, that is said and the window stays, to go on.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { useState } from "react";

import { AT, ChannelWordsOf } from "./channelMark";
import { act } from "./act";
import { Confirm } from "./Confirm";
import * as I from "./icons";
import type { Words } from "./words";

export function GuestAccess(o: { t: Words; channel: { id: string; name: string }; allowed: boolean; manages: boolean }) {
  const { t, channel, allowed } = o;
  const [asking, setAsking] = useState<"" | "restrict" | "allow">("");
  const [busy, setBusy] = useState(false);
  const restricts = asking === "restrict";
  const turn = async () => {
    setBusy(true);
    const went = await act("admin.conversations.setConversationPrefs", { channel_id: channel.id, prefs: JSON.stringify({ guest_access: { enabled: !restricts } }) });
    setBusy(false);
    if (went) setAsking("");
  };
  return (
    <div className="m-card-row">
      <div>
        <strong>{t("guestAccess")}</strong>
        <p className="m-card-state">
          {allowed ? <I.Check size={16} className="m-state-on" /> : <I.Close size={16} className="m-state-off" />}
          {t(allowed ? "guestAccessOn" : "guestAccessOff")}
        </p>
      </div>
      {o.manages && <button type="button" className="m-link-button" onClick={() => setAsking(allowed ? "restrict" : "allow")}>{t(allowed ? "guestAccessRestrict" : "guestAccessAllow")}</button>}
      {asking && (
        <Confirm t={t} title={t(restricts ? "guestAccessRestrictTitle" : "guestAccessAllowTitle")} yes={t(restricts ? "guestAccessRestrict" : "guestAccessAllow")}
          danger={restricts} off={busy} onClose={() => setAsking("")} onYes={() => void turn()}>
          <p>{sentencePlaces({ channel: <strong><ChannelWordsOf id={channel.id} said={`#${AT}`} name={channel.name} /></strong> }, (at) => t(restricts ? "guestAccessRestrictHelp" : "guestAccessAllowHelp", at))}</p>
        </Confirm>
      )}
    </div>
  );
}
