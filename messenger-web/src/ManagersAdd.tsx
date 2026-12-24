// The window adding a channel's managers, from its details (채널 매니저 › 편집,
// or "채널 매니저 추가"): its members picked by name — a manager is one of them
// already —, made managers together on 추가.
import { useState } from "react";

import { AT, channelText, ChannelWords, useChannelLocked } from "./channelMark";
import { callMethod } from "./api";
import { Over } from "./Confirm";
import { whyWords } from "./FailedLine";
import * as I from "./icons";
import { PeoplePicker, type Choice } from "./PeoplePicker";
import type { Words } from "./words";

export function ManagersAdd(props: { t: Words; channel: { id: string; name: string }; members: Choice[]; managers: string[]; onClose: () => void; onAdded: () => void }) {
  const { t } = props;
  const [picked, setPicked] = useState<string[]>([]);
  const [going, setGoing] = useState(false);
  const [why, setWhy] = useState("");
  const locked = useChannelLocked(props.channel.id), named = t("managersAddTitle", { channel: `# ${AT}` });
  const title = channelText(named, props.channel.name, locked);
  async function add() {
    setGoing(true);
    setWhy("");
    const answer = await callMethod("admin.roles.addAssignments", { role_id: "Rl0A", entity_ids: props.channel.id, user_ids: picked.join(",") });
    setGoing(false);
    if (!answer.ok) return setWhy(whyWords(t, answer.error));
    props.onAdded();
  }
  return (
    <Over onClose={props.onClose}>
      <form className="m-modal m-channel-rules" role="dialog" aria-label={title} onClick={(event) => event.stopPropagation()}
        onSubmit={(event) => (event.preventDefault(), void add())}>
        <div className="m-dialog-head">
          <h2><ChannelWords said={named} name={props.channel.name} locked={locked} size={18} /></h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <p>{t("managersAddHelp")}</p>
        <PeoplePicker t={t} label={t("managersPick")} placeholder={t("managersPick")} autoFocus
          choices={props.members.filter((one) => !props.managers.includes(one.id))} picked={picked} onPick={setPicked} />
        {why && <p className="m-start-error" role="alert">{why}</p>}
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
          <button type="submit" className="m-green" disabled={going || picked.length === 0}>{t("managersAddYes")}</button>
        </div>
      </form>
    </Over>
  );
}
