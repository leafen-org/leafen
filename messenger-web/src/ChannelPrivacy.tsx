// Making a channel private or public again from its Settings tab, the rows and
// the windows they ask in, each window naming the channel with its mark and
// saying what the change means. The row shows to whom the server says may (the
// channel's can_change_privacy — the workspace's account types, its
// organization's administrators and, to make it private, its channel managers);
// the window closes at the press and what it answers is read again, or why not
// is said.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { useState } from "react";

import { callMethod } from "./api";
import { AT, ChannelWords } from "./channelMark";
import { Confirm } from "./Confirm";
import { whyWords } from "./FailedLine";
import * as I from "./icons";
import type { Words } from "./words";


export function ChannelPrivacy(props: {
  t: Words;
  channel: { id: string; name: string; is_general?: boolean; is_private?: boolean; can_change_privacy?: boolean };
  workspace: string;
  onChanged: () => void;
  onFailed: (why: string) => void;
}) {
  const { t, channel } = props;
  const [asking, setAsking] = useState<"private" | "public" | null>(null);
  const run = async (method: string) => {
    setAsking(null);
    const answer = await callMethod(method, { channel_id: channel.id });
    if (answer.ok) props.onChanged();
    else props.onFailed(whyWords(t, answer.error));
  };
  return (
    <>
      {ChannelPrivacy.shows(channel) && (
        <button type="button" className="m-settings-row" onClick={() => setAsking(channel.is_private ? "public" : "private")}>
          {channel.is_private ? <I.Hash size={18} /> : <I.Lock size={18} />}
          {t(channel.is_private ? "makePublic" : "makePrivate")}
        </button>
      )}
      {asking === "private" && (
        <Confirm t={t} title={t("makePrivateTitle")} yes={t("makePrivateYes")} danger roomy onClose={() => setAsking(null)} onYes={() => void run("admin.conversations.convertToPrivate")}>
          <div className="m-confirm-body">
            <p><ChannelWords said={t("makePrivateHelp", { channel: AT })} name={channel.name} marking="always" hashIcon size={15} /></p>
            <ul>
              <li>{t("makePrivateHelp1")}</li>
              <li>{sentencePlaces({ workspace: <strong>{props.workspace}</strong> }, (at) => t("makePrivateHelp2", at))}</li>
            </ul>
          </div>
        </Confirm>
      )}
      {asking === "public" && (
        <Confirm t={t} title={t("makePublicTitle")} yes={t("makePublicYes")} roomy onClose={() => setAsking(null)} onYes={() => void run("admin.conversations.convertToPublic")}>
          <div className="m-confirm-body">
            <p><ChannelWords said={t("makePublicHelp", { channel: AT })} name={channel.name} locked marking="always" size={15} /></p>
            <ul>
              <li>{t("makePublicHelp1")}</li>
              <li>{t("makePublicHelp2")}</li>
            </ul>
          </div>
        </Confirm>
      )}
    </>
  );
}

/** Whether the row shows: to whom the server says may, never for the general channel. */
ChannelPrivacy.shows = (channel: { is_general?: boolean; can_change_privacy?: boolean }) => !channel.is_general && Boolean(channel.can_change_privacy);
