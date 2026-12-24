// The addresses people are invited by: each a chip with the paper plane it goes
// by, made as a comma, a space or Enter ends one and at once for pasted ones;
// taken out by the chips' keys (chipPick.ts). The invite window has it, and
// the step after a new workspace is named.
import type { KeyboardEvent } from "react";

import { takesValues, typedValues, valuesSoFar } from "@leafen/shared-web/typedValues";

import { useChipPick } from "./chipPick";
import * as I from "./icons";
import type { Words } from "./words";

/** Addresses written in words, each apart. */
export function splitAddresses(words: string): string[] {
  return typedValues(words, "spaces", "semicolons");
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
    const { ended, typing: last } = valuesSoFar(words, "spaces", "semicolons");
    if (ended.length) props.onChips([...chips, ...ended.filter((one, at) => !chips.includes(one) && ended.indexOf(one) === at)]);
    props.onTyping(last);
  };
  const keys = useChipPick(chips.length, (at) => props.onChips(chips.filter((_, other) => other !== at)));
  const onKey = (event: KeyboardEvent<HTMLInputElement>) => {
    if (keys.keys(event) || event.nativeEvent.isComposing) return;
    if (event.key === "Enter" && typing.trim()) (event.preventDefault(), type(`${typing},`));
  };
  return (
    <span className="m-name-field m-chip-field m-invite-emails">
      {chips.map((one, at) => (
        <span key={one} className="m-chip" {...keys.chip(at)}>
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
        {...takesValues(type, props.onTyping)}
        {...keys.words}
        onKeyDown={onKey}
      />
    </span>
  );
}
