// An emoji by its name, drawn wherever one shows: its character, the
// picture of one the workspace's people added, or its :name: when there is
// none such.
import { useSyncExternalStore, type ReactNode } from "react";

import { emojiChar, emojiNamed, onOwnEmoji, ownEmojiCount, ownEmojiPicture } from "./emoji";
import { useMyPref } from "./myPrefs";

/** Has what calls it drawn again as the workspace's own emoji come or change:
 * words written before their pictures were known show them then. */
export function useOwnEmoji() {
  useSyncExternalStore(onOwnEmoji, ownEmojiCount);
}

export function EmojiFace({ name }: { name: string }) {
  useOwnEmoji();
  const bare = name.replace(/^:|:$/g, "");
  // 환경설정 › 메시지 및 미디어 "이모티콘을 일반 텍스트로 표시".
  if (useMyPref("emoji_plain") === "true") return <>{`:${bare}:`}</>;
  const picture = ownEmojiPicture(bare);
  if (picture) return <img className="m-own-emoji" src={picture} alt={`:${bare}:`} title={`:${bare}:`} draggable={false} />;
  return <>{emojiChar(bare) ?? `:${bare}:`}</>;
}

/** Words with emoji written ":name:" in them (a canvas's or a file's
 * title), each such emoji drawn, as Slack's titles show them; a ":name:" of
 * no emoji stays words. */
export function EmojiWords({ text }: { text: string }) {
  useSyncExternalStore(onOwnEmoji, ownEmojiCount);
  const parts: ReactNode[] = [];
  let last = 0;
  for (const match of text.matchAll(/:([a-z0-9_+'-]+(?:::skin-tone-[2-6])?):/g)) {
    const at = match.index ?? 0;
    if (!emojiNamed(match[1]!) && !ownEmojiPicture(match[1]!)) continue;
    if (at > last) parts.push(text.slice(last, at));
    parts.push(<EmojiFace key={at} name={match[1]!} />);
    last = at + match[0].length;
  }
  if (last < text.length) parts.push(text.slice(last));
  return <>{parts}</>;
}
