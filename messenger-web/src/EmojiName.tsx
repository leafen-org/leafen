// A name typed with an emoji of its own before it: a section's, a view's of the
// activity.
import { useRef, useState } from "react";

import { EmojiFace } from "./EmojiFace";
import { EmojiPicker } from "./EmojiPicker";
import * as I from "./icons";
import { Under } from "./Under";
import type { Words } from "./words";

export function EmojiName(props: {
  t: Words;
  id: string;
  label: string;
  placeholder: string;
  name: string;
  emoji: string;
  // Wanted and not there: the field stands out.
  wanting?: boolean;
  // Emptied at its end.
  clears?: boolean;
  // How many letters it may still take, at its end.
  counts?: boolean;
  onName: (name: string) => void;
  onEmoji: (emoji: string) => void;
}) {
  const { t } = props;
  const [picking, setPicking] = useState(false);
  const field = useRef<HTMLInputElement>(null);
  return (
    <div className={`m-name-field m-section-name${props.wanting ? " m-wanting" : ""}`}>
      <span className="m-menu-holder">
        <button type="button" className="m-icon-button" aria-label={t("emoji")} onClick={() => setPicking(!picking)}>
          {props.emoji ? <EmojiFace name={props.emoji} /> : <I.Smile size={18} />}
        </button>
        {picking && (
          <Under plain label={t("emoji")} onClose={() => setPicking(false)}>
            <EmojiPicker t={t} onPick={(picked) => (props.onEmoji(picked), setPicking(false))} onClose={() => setPicking(false)} />
          </Under>
        )}
      </span>
      <input id={props.id} ref={field} autoFocus value={props.name} maxLength={80} aria-label={props.label} aria-invalid={props.wanting || undefined}
        placeholder={props.placeholder} onChange={(event) => props.onName(event.target.value)} />
      {props.counts && <span className="m-name-left">{80 - [...props.name].length}</span>}
      {props.clears && props.name && (
        <button type="button" className="m-icon-button m-section-clear" aria-label={t("clearAll")} onClick={() => (props.onName(""), field.current?.focus())}>
          <I.Clear size={16} />
        </button>
      )}
    </div>
  );
}
