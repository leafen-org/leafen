// A screen reader is told each new message of the conversation in front as it
// comes, by 환경설정 › 접근성 › 스크린 리더 공지 "현재 대화에서 새 메시지를
// 자동으로 읽음" (on as it comes): the newest message's sender and words, said
// once, the reader's own and those there as it opened not, nor one given no
// words (of a person the reader hid — MessageList.tsx).
import { useEffect, useRef, useState } from "react";

import { conversationLine } from "./conversationLine";
import { useLive } from "./liveBus";
import type { ShownMessage } from "./Message";
import { plainLines } from "./mrkdwn";
import { useMyPref } from "./myPrefs";
import { namesTogether } from "./namesSaid";
import type { Words } from "./words";

/** What was done, told to a screen reader alone (act.ts's sayAloud): a message pinned, a conversation marked unread or
 * read. The same said again is told again. */
export function ToldAloud() {
  const [told, setTold] = useState("");
  useLive((event) => event.type === "aloud" && setTold((now) => (now === event.words ? `${now}\u00a0` : String(event.words))));
  return <div className="m-said-aloud" aria-live="polite">{told}</div>;
}

/** A message as it is read out: whose it is and its words, a line the messenger wrote in the reader's own language as it is shown. */
export function aloudWords(t: Words, message: ShownMessage, names: Record<string, string>, me: string): string {
  const { moved } = message;
  const who = message.user === "USLACKBOT" ? t("systemName") : message.name;
  if (moved) {
    const user = names[moved.user] ?? moved.user, to = namesTogether(moved.people.filter((id) => id !== me).map((id) => names[id] ?? id));
    return `${who}: ${moved.out ? t("historyMovedOut", { user, to }) : t("historyMovedIn", { user })}`;
  }
  return conversationLine(t, { ...message.fields, subtype: message.subtype, text: message.text }, names[message.user] ?? who) ?? `${who}: ${plainLines(message.text, names)}`;
}

export function SaidAloud({ newest }: { newest: { ts: string; mine: boolean; words: string } | null }) {
  const on = useMyPref("reader_new_messages") !== "false";
  const seen = useRef<string | null>(null);
  const [said, setSaid] = useState("");
  useEffect(() => {
    if (!newest) return;
    const before = seen.current;
    seen.current = newest.ts;
    if (before !== null && newest.ts > before && !newest.mine && on && newest.words) setSaid(newest.words);
  }, [newest?.ts]);
  return <div className="m-said-aloud" aria-live="polite">{on ? said : ""}</div>;
}
