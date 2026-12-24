// What a copy button says for a moment after it is pressed, and copying
// what is said in a notice as it went; the copying is every app's one way
// (@leafen/shared-web/copyText: the browser's clipboard, a hidden text box,
// else a card with the words to copy by hand).
import { useRef, useState } from "react";
import { copyText } from "@leafen/shared-web/copyText";

import { sayAloud } from "./act";
import { callMethod } from "./api";
import { whyWords } from "./FailedLine";
import type { Words } from "./words";

/** Copying words, saying it went; and a message's link (chat.getPermalink), which a screen reader alone is told of. */
export function copiers(t: Words, say: (text: string) => void, sayFailed: (text: string) => void) {
  const copyAndSay = (text: string, said: string) => void copyText(text).then((copied) => copied && say(said));
  const copyMessageLink = async (channel: string, ts: string) => {
    const answer = await callMethod("chat.getPermalink", { channel, message_ts: ts });
    if (!answer.ok) sayFailed(whyWords(t, answer.error));
    else if (await copyText(answer.permalink)) sayAloud(t("linkCopied"));
  };
  return { copyAndSay, copyMessageLink };
}

/** A copy button's "Copied" for a moment after it copied (key names the button). */
export function useCopied(): { said: string; copy: (key: string, text: string) => Promise<boolean> } {
  const [said, setSaid] = useState("");
  const timer = useRef(0);
  const copy = async (key: string, text: string) => {
    const copied = await copyText(text);
    window.clearTimeout(timer.current);
    setSaid(copied ? key : "");
    if (copied) timer.current = window.setTimeout(() => setSaid(""), 2000);
    return copied;
  };
  return { said, copy };
}
