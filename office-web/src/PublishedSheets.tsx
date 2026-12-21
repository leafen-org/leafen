// Which of a workbook's sheets are published to the web, in the publish window's settings (PublishWindow.tsx), as the
// original's: a pill with a list under it — the entire document, or the sheets ticked one by one once that is off.
import { useEffect, useRef, useState } from "react";
import { CheckIcon } from "@leafen/shared-web/icons";
import { t } from "./i18n";

export function PublishedSheets({ sheets, whole, picked, busy, onPick }: {
  /** The sheets the workbook shows, by name. */
  sheets: string[];
  whole: boolean;
  picked: string[];
  busy: boolean;
  onPick: (whole: boolean, names: string[]) => void;
}) {
  const [open, setOpen] = useState(false);
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!open) return;
    const away = (event: PointerEvent) => !box.current?.contains(event.target as Node) && setOpen(false);
    document.addEventListener("pointerdown", away, true);
    return () => document.removeEventListener("pointerdown", away, true);
  }, [open]);
  const line = (name: string, label: string, on: boolean, off: boolean, act: () => void) => (
    <button key={name} type="button" role="menuitemcheckbox" aria-checked={on} aria-disabled={off || undefined} onClick={() => !off && !busy && act()}>
      <span className="menu-check">{on && <CheckIcon size={18} />}</span>{label}
    </button>
  );
  // One published that the workbook shows no more — hidden, renamed or deleted — is listed while it is ticked, to be let go of.
  const all = [...sheets, ...picked.filter((name) => !sheets.includes(name))];
  return (
    <div className="publish-sheets" ref={box} onKeyDown={(event) => open && event.key === "Escape" && (event.stopPropagation(), setOpen(false))}>
      <button type="button" className="pill" aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)}>
        {whole ? t("publish.whole") : !picked.length ? t("publish.noSheets") : picked.length === 1 ? picked[0] : t("publish.sheetsPicked", { count: picked.length })}
        <span aria-hidden>{open ? "▴" : "▾"}</span>
      </button>
      {open && (
        <div role="menu" aria-label={t("publish.sheetsPublished")}>
          {line("", t("publish.whole"), whole, false, () => onPick(!whole, []))}
          {all.map((name) => line(`s${name}`, name, whole || picked.includes(name), whole, () => onPick(false, picked.includes(name) ? picked.filter((one) => one !== name) : [...picked, name])))}
        </div>
      )}
    </div>
  );
}
