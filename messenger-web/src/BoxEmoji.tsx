// A message box's emoji button and the picker it opens, at the box's start
// the emoji picked goes where the caret was as the button was pressed
// (Composer.tsx is the box).
import { useRef, useState, type CSSProperties, type RefObject } from "react";
import { sidesOf } from "@leafen/shared-web/readingSides";

import { choose, ensureLines, insertEmoji } from "./editing";
import { emojiChar, ownEmojiPicture } from "./emoji";
import { EmojiPicker } from "./EmojiPicker";
import * as I from "./icons";
import { Catch } from "./Under";
import type { Words } from "./words";

/** The button, where the box's tools are, and the picker, where it opens over the box. */
export function useBoxEmoji(o: { t: Words; editor: RefObject<HTMLDivElement | null>; onPicked: () => void }) {
  const { t, editor } = o;
  const range = useRef<Range | null>(null);
  const [at, setAt] = useState<CSSProperties | null>(null);
  const button = (
    <button
      type="button"
      className="m-icon-button"
      aria-label={t("emoji")}
      title={t("emoji")}
      onMouseDown={(event) => event.preventDefault()}
      onClick={(event) => {
        const selection = window.getSelection();
        range.current = selection && selection.rangeCount > 0 && editor.current?.contains(selection.anchorNode) ? selection.getRangeAt(0).cloneRange() : null;
        const button = event.currentTarget.getBoundingClientRect(), box = event.currentTarget.closest(".m-composer")?.getBoundingClientRect() ?? button;
        setAt({ position: "fixed", insetInlineStart: sidesOf(box).start - 4, bottom: window.innerHeight - button.top + 8 }); // at the box's start
      }}
    >
      <I.Smile size={18} />
    </button>
  );
  const picker = at && (
    <>
      <Catch onClose={() => setAt(null)} />
      <EmojiPicker
        t={t}
        style={at}
        onClose={() => setAt(null)}
        onPick={(name) => {
          setAt(null);
          const box = editor.current;
          if (!box) return;
          box.focus();
          ensureLines(box);
          if (range.current) choose(range.current);
          insertEmoji(emojiChar(name) ?? `:${name}:`, name, ownEmojiPicture(name));
          o.onPicked();
        }}
      />
    </>
  );
  return { button, picker };
}
