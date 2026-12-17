// The mark beside a file's name where someone outside the organization can
// open it, or owns it: pressed, it says what that means.
import { useState } from "react";
import { createPortal } from "react-dom";
import { t } from "../i18n";
import { useEscape } from "./parts";
import "./share.css";

export function OutsideMark() {
  const [from, setFrom] = useState<DOMRect | null>(null);
  return (
    <span className="outside-mark">
      <button aria-expanded={from !== null} onClick={(event) => setFrom(event.currentTarget.getBoundingClientRect())}>
        {t("share.outside")}
      </button>
      {from && createPortal(<Said from={from} onClose={() => setFrom(null)} />, document.body)}
    </span>
  );
}

function Said({ from, onClose }: { from: DOMRect; onClose: () => void }) {
  useEscape(onClose);
  return (
    <>
      <div className="scrim clear" onMouseDown={onClose} />
      <div className="outside-said" role="dialog" aria-label={t("share.outside")} style={{ left: Math.min(from.left, window.innerWidth - 336), top: from.bottom + 8 }}>
        <strong>{t("share.outsideSaid")}</strong>
        <span>{t("share.outsideCare")}</span>
        <button className="text-button" onClick={onClose}>
          {t("dialog.ok")}
        </button>
      </div>
    </>
  );
}
