// The line under the box written in: which key starts a new line — Shift +
// Return while Return sends, Return itself where one chose that ⌘Return sends
// (환경설정 › 고급) — the keys in bold.
import { useMyPref } from "./myPrefs";
import type { Words } from "./words";

export function NewLineHint({ t }: { t: Words }) {
  const returnStarts = useMyPref("enter_newline") === "true";
  const words = t(returnStarts ? "newLineHintReturn" : "newLineHint");
  const keys = t(returnStarts ? "newLineKeysReturn" : "newLineKeys");
  const at = words.indexOf(keys);
  return (
    <div className="m-newline-hint">
      {at < 0 ? words : <>{words.slice(0, at)}<strong>{keys}</strong>{words.slice(at + keys.length)}</>}
    </div>
  );
}
