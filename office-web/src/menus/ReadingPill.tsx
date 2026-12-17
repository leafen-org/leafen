// The toolbar's 'View only' of a file only read, as the original's viewer has
// it: pressed, a card under it says the file can only be viewed and asks the
// owner for edit access by its button. One who may edit the file, reading it
// here for another cause, is only told so.
import { useEffect, useRef, useState } from "react";
import { EyeIcon } from "@leafen/shared-web/icons";
import { t, type MessageKey } from "../i18n";

export function ReadingPill({ label, onAsk }: { label: MessageKey; onAsk?: () => void }) {
  const button = useRef<HTMLButtonElement>(null);
  const card = useRef<HTMLDivElement>(null);
  const [at, setAt] = useState<{ left: number; top: number } | null>(null);
  useEffect(() => {
    if (!at) return;
    const away = (event: PointerEvent) => {
      if (!card.current?.contains(event.target as Node) && !button.current?.contains(event.target as Node)) setAt(null);
    };
    document.addEventListener("pointerdown", away, true);
    return () => document.removeEventListener("pointerdown", away, true);
  }, [at]);
  if (!onAsk) return <span className="reading-pill"><EyeIcon size={20} />{t(label)}</span>;
  const [before, after] = t("reading.card").split("{view}");
  return (
    <>
      <button ref={button} type="button" className="reading-pill" aria-haspopup="dialog" aria-expanded={at !== null}
        onClick={() => setAt(at ? null : (({ left, bottom }) => ({ left, top: bottom }))(button.current!.getBoundingClientRect()))}>
        <EyeIcon size={20} />{t(label)}
      </button>
      {at && (
        <div ref={card} className="reading-card" role="dialog" aria-label={t(label)} style={{ left: at.left, top: at.top }}
          onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), setAt(null), button.current?.focus())}>
          <p>{before}<b>{t("reading.view")}</b>{after}</p>
          <button type="button" className="reading-ask" autoFocus onClick={() => (setAt(null), onAsk())}>{t("reading.askEdit")}</button>
        </div>
      )}
    </>
  );
}
