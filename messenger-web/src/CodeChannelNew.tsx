// A code channel made from a message, as Slack's message menu makes one
// (코드 채널 만들기): an agent to choose — one of the apps here that work in
// code channels —, what to ask of it, in a box with its formatting, emoji, @
// and files, and the message it is about. Create (Enter in the box too)
// makes the agent's code channel, linked to that message, whose first
// message is the asking with the agent called on, and opens it.
import { useContext, useRef, useState } from "react";

import { acted } from "./act";
import { Over } from "./Confirm";
import { Composer, type Taken } from "./Composer";
import * as I from "./icons";
import { KitPlaceContext } from "./kit/screen";
import { broadcast } from "./liveBus";
import type { ShownMessage } from "./Message";
import { RichBlocks, MrkdwnText } from "./MessageText";
import { clockShape } from "./myPrefs";
import { richBlocks } from "./richtext";
import { SelectField } from "./SelectField";
import type { SentFile } from "./sendFiles";
import { Avatar, IconButton } from "./ui";
import type { Words } from "./words";

export function CodeChannelNew(props: { t: Words; language: string; message: ShownMessage; channel: string; me: string; names: Record<string, string>; onClose: () => void }) {
  const { t, message } = props;
  const apps = useContext(KitPlaceContext);
  const agents = (apps?.offers.apps ?? []).filter((app) => app.is_installed && app.code_channels && app.bot_user);
  const [agent, setAgent] = useState("");
  const [going, setGoing] = useState(false);
  const take = useRef<(() => Taken) | null>(null);
  const picker = useRef<HTMLInputElement>(null);
  const people = Object.entries(props.names).map(([id, name]) => ({ id, name }));
  const blocks = richBlocks(message.blocks);
  const name = props.names[message.user] || message.name;
  // What the server said where it refused (the box's words go back), none where it went.
  async function start(text: string, said?: string, files?: SentFile[]): Promise<string | null> {
    if (!agent || going) return "";
    setGoing(true);
    const answer = await acted("agents.conversations.start", {
      app_id: agent,
      origin_channel_id: props.channel,
      origin_message_ts: message.ts,
      ...(text || said ? { text, blocks: said ?? "" } : {}),
      ...(files?.length ? { files: JSON.stringify(files.map((file) => ({ id: file.id, title: file.title }))) } : {}),
    });
    setGoing(false);
    if (!answer.ok) return String(answer.error ?? "");
    props.onClose();
    broadcast({ type: "open_message", channel: String(answer.channel_id) });
    return null;
  }
  async function create() {
    const asked = take.current?.() ?? "empty";
    if (asked === "refused") return;
    const why = await start(asked === "empty" ? "" : asked.text, asked === "empty" ? undefined : asked.blocks, asked === "empty" ? undefined : asked.files);
    if (why !== null && asked !== "empty") asked.restore(why);
  }
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-code-new" role="dialog" aria-label={t("codeChannelMake")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2><I.Code size={20} />{t("codeChannelMake")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <label className="m-field-label m-code-new-label" htmlFor="m-code-new-agent">{t("codeChannelAgent")}</label>
        <SelectField id="m-code-new-agent" label={t("codeChannelAgent")} value={agent} search placeholder={t("codeChannelAgentPick")}
          options={agents.map((app) => ({ value: app.id, label: app.name }))} onChange={setAgent} />
        <span className="m-field-label m-code-new-label">{t("codeChannelPrompt")}</span>
        <Composer t={t} language={props.language} people={people} names={props.names} placeholder={t("codeChannelPromptHint")} takeRef={take} toolsAway
          onSend={(text, _also, said) => start(text, said)} onSendFiles={(text, said, files) => start(text, said, files)}
          tools={(_insert, addFiles) => (
            <>
              <IconButton label={t("codeChannelUpload")} onClick={() => picker.current?.click()}><I.CloudUpload size={18} /></IconButton>
              <input ref={picker} type="file" multiple hidden onChange={(event) => (addFiles([...(event.target.files ?? [])]), (event.target.value = ""))} />
            </>
          )} />
        <p className="m-code-new-help">{t("codeChannelHelp")}</p>
        <div className="m-code-new-card">
          <Avatar name={name} id={message.user} size={36} />
          <div>
            <span className="m-shared-name">{name}</span>
            <span className="m-shared-when">{new Intl.DateTimeFormat(props.language, clockShape()).format(new Date(Number(message.ts) * 1000))}</span>
            <div className="m-text">
              {blocks.length > 0 ? <RichBlocks blocks={blocks} names={props.names} me={props.me} /> : <MrkdwnText text={message.text} names={props.names} me={props.me} />}
            </div>
          </div>
        </div>
        <div className="m-modal-buttons">
          <button type="button" className="m-outline" onClick={props.onClose}>{t("cancel")}</button>
          <button type="button" className="m-green" disabled={!agent || going} onClick={() => void create()}>{t("codeChannelCreate")}</button>
        </div>
      </div>
    </Over>
  );
}
