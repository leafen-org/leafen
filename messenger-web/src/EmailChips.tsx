// The addresses people are invited by, as Slack's take them: each a chip with
// the paper plane it goes by, made as a comma, a space or Enter ends one and
// at once for pasted ones; Backspace in an empty box takes the last back.
// The invite window has it, and the step after a new workspace is named.
import type { KeyboardEvent } from "react";

import * as I from "./icons";
import type { Words } from "./words";

/** Addresses written in words, each apart. */
export function splitAddresses(words: string): string[] {
  return words.split(/[\s,;]+/).filter(Boolean);
}

export function EmailChips(props: {
  t: Words;
  chips: string[];
  // What is being typed, not yet a chip.
  typing: string;
  onChips: (chips: string[]) => void;
  onTyping: (words: string) => void;
  placeholder: string;
  autoFocus?: boolean;
}) {
  const { t, chips, typing } = props;
  const type = (words: string) => {
    const parts = words.split(/[\s,;]+/);
    const last = parts.pop() ?? "";
    if (parts.some(Boolean)) props.onChips([...chips, ...parts.filter((one, at) => one && !chips.includes(one) && parts.indexOf(one) === at)]);
    props.onTyping(last);
  };
  const onKey = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.key === "Enter" && typing.trim()) (event.preventDefault(), type(`${typing},`));
    else if (event.key === "Backspace" && !typing && chips.length > 0) (event.preventDefault(), props.onChips(chips.slice(0, -1)));
  };
  return (
    <span className="m-name-field m-chip-field m-invite-emails">
      {chips.map((one) => (
        <span key={one} className="m-chip">
          <I.Send size={14} />
          {one}
          <button type="button" aria-label={t("close")} onClick={() => props.onChips(chips.filter((other) => other !== one))}><I.Close size={14} /></button>
        </span>
      ))}
      <input
        autoFocus={props.autoFocus}
        value={typing}
        aria-label={t("emailAddresses")}
        placeholder={chips.length === 0 ? props.placeholder : ""}
        onChange={(event) => type(event.target.value)}
        onKeyDown={onKey}
      />
    </span>
  );
}
