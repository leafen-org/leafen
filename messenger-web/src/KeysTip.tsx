// Someone who goes round one part of the screen by Tab again and again is
// looking for the next one (tabStops.ts): they are told, once on this device,
// which keys go there, and which along a row or a list.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { useEffect, useRef, useState } from "react";

import { Over } from "./Confirm";
import { keep, kept } from "./kept";
import { useLive } from "./liveBus";
import type { Words } from "./words";

const TOLD = "keys-tip";
const MAC = /Mac|iPhone|iPad/.test(navigator.platform);

const Keys = ({ keys }: { keys: string[] }) => <span className="m-keys-tip-keys">{keys.map((key) => <kbd key={key} className="m-cap">{key}</kbd>)}</span>;

export function KeysTip({ t }: { t: Words }) {
  const [open, setOpen] = useState(false);
  const yes = useRef<HTMLButtonElement>(null);
  useLive((event) => {
    if (event.type === "keys_tip" && !kept(TOLD)) setOpen(true);
  });
  useEffect(() => void (open && yes.current?.focus()), [open]);
  if (!open) return null;
  const close = () => (keep(TOLD, "1"), setOpen(false));
  return (
    <Over onClose={close}>
      <div className="m-modal m-edit-dialog m-keys-tip" role="alertdialog" aria-label={t("keysTipTitle")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head"><h2>{t("keysTipTitle")}</h2></div>
        <ul>
          <li>{sentencePlaces({ next: <Keys keys={MAC ? ["⌃", "⌘", "→"] : ["F6"]} />, previous: <Keys keys={MAC ? ["⌃", "⌘", "←"] : ["Shift", "F6"]} /> }, (at) => t("keysTipSections", at))}</li>
          <li>{t("keysTipArrows")}</li>
        </ul>
        <div className="m-modal-buttons"><button ref={yes} type="button" className="m-green" onClick={close}>{t("ctOk")}</button></div>
      </div>
    </Over>
  );
}
