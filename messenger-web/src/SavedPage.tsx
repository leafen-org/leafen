// 저장됨: a page of its own in the conversation's place — the files the reader
// saved, then the messages, each under the conversation it was said in, read on
// a page at a time as the list's end comes into view —, read again as it is
// opened.
import { useEffect } from "react";

import { AT, ChannelWordsOf } from "./channelMark";
import { Message, type MessageActions, type ShownMessage } from "./Message";
import { ReadEnd } from "./ReadEnd";
import type { Read } from "./useRead";
import { SavedFiles } from "./SavedFiles";
import type { Words } from "./words";

export function SavedPage(props: {
  t: Words;
  language: string;
  names: Record<string, string>;
  saved: (ShownMessage & { channel: string; channelName: string })[];
  channelName: (id: string) => string | undefined;
  actions: MessageActions;
  load: () => Promise<void>;
  read: Pick<Read<unknown>, "left" | "reading" | "why" | "next" | "again">;
}) {
  const { t, saved } = props;
  useEffect(() => void props.load(), []);
  return (
    <>
      <div className="m-header">
        <span className="m-title">{t("saved")}</span>
      </div>
      <div className="m-messages">
        <SavedFiles t={t} none={saved.length === 0} />
        {saved.map((item) => (
          <div key={`${item.channel}-${item.ts}`}>
            <div className="m-list-where"><ChannelWordsOf id={item.channel} said={`# ${AT}`} name={props.channelName(item.channel) ?? item.channelName ?? ""} /></div>
            <Message t={t} language={props.language} message={item} follows={false} actions={{ ...props.actions, onThread: undefined }} names={props.names} />
          </div>
        ))}
        <ReadEnd t={t} read={props.read} words={t("savedItemsFailed")} />
      </div>
    </>
  );
}
