// A screen reader is told each new message of the conversation in front as
// it comes, as Slack's 환경설정 › 접근성 › 스크린 리더 공지 "현재 대화에서 새
// 메시지를 자동으로 읽음" (on as it comes): the newest message's sender and
// words, said once, the reader's own and those there as it opened not.
import { useEffect, useRef, useState } from "react";

import { useMyPref } from "./myPrefs";

export function SaidAloud({ newest }: { newest: { ts: string; mine: boolean; words: string } | null }) {
  const on = useMyPref("reader_new_messages") !== "false";
  const seen = useRef<string | null>(null);
  const [said, setSaid] = useState("");
  useEffect(() => {
    if (!newest) return;
    const before = seen.current;
    seen.current = newest.ts;
    if (before !== null && newest.ts > before && !newest.mine && on) setSaid(newest.words);
  }, [newest?.ts]);
  return <div className="m-said-aloud" aria-live="polite">{on ? said : ""}</div>;
}
