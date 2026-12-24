// The mark beside a file's name where someone outside the organization can
// open it, or owns it: pressed, it says what that means.
import { useState } from "react";
import { createPortal } from "react-dom";
import { sidesOf } from "@leafen/shared-web/readingSides";
import { t } from "../i18n";
import { Icon } from "../icons";
import { useKeyboardBack } from "../shell/keyboardPlace";
import { LearnMore, useEscape } from "./parts";
import "./share.css";

export function OutsideMark() {
  const [from, setFrom] = useState<DOMRect | null>(null);
  return (
    <span className="outside-mark">
      <button aria-expanded={from !== null} onClick={(event) => setFrom(event.currentTarget.getBoundingClientRect())}>
        <Icon name="building" size={14} />
        {t("share.outside")}
      </button>
      {from && createPortal(<Said from={from} onClose={() => setFrom(null)} />, document.body)}
    </span>
  );
}

function Said({ from, onClose }: { from: DOMRect; onClose: () => void }) {
  useEscape(onClose);
  useKeyboardBack();
  // Under the mark, its middle at the mark's as far as the window has room, and its point always at it.
  const { start, end } = sidesOf(from), middle = (start + end) / 2;
  const at = Math.max(16, Math.min(middle - 160, window.innerWidth - 336));
  return (
    <>
      <div className="scrim clear" onMouseDown={onClose} />
      <div className="outside-said" role="dialog" aria-label={t("share.outside")} style={{ insetInlineStart: at, top: from.bottom + 24, ["--at" as string]: `${middle - at}px` }}>
        <strong>{t("share.outsideSaid")}</strong>
        <span>{t("share.outsideCare")} <LearnMore /></span>
        <button className="text-button" onClick={onClose}>
          {t("dialog.ok")}
        </button>
      </div>
    </>
  );
}
