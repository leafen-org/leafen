// A document's mode at its head while it is read in Viewing, its toolbar, whose end the mode has otherwise, gone
// (editorModes.tsx): a round button with the mode's mark, and under it the list of modes to go back by.
import { useEffect, useRef, useState } from "react";
import { sidesOf } from "@leafen/shared-web/readingSides";
import { t } from "../i18n";
import { docModeLines } from "./docModes";
import { nowhere } from "./here";
import { ToolMark } from "./icons";
import { Lines } from "./Lines";
import type { Page } from "./types";

export function ModePill({ page }: { page: Page }) {
  const button = useRef<HTMLButtonElement>(null);
  const [at, setAt] = useState<{ start: number; end: number; top: number; quiet: boolean } | null>(null);
  useEffect(() => {
    if (!at) return;
    const away = (event: PointerEvent) => !button.current?.parentElement?.contains(event.target as Node) && setAt(null);
    window.addEventListener("pointerdown", away, true);
    return () => window.removeEventListener("pointerdown", away, true);
  }, [at]);
  const press = (byPointer: boolean) => {
    const box = button.current!.getBoundingClientRect();
    setAt(at ? null : { ...sidesOf(box), top: box.bottom + 2, quiet: byPointer });
  };
  return (
    <span className="mode-pill">
      <button ref={button} type="button" aria-haspopup="menu" aria-expanded={at !== null} aria-label={t("mode.viewingNow")} title={t("mode.viewingNow")}
        onClick={(event) => press(event.detail > 0)}>
        <ToolMark name="viewing" />
        <span className="tool-under" aria-hidden>▾</span>
      </button>
      {at && (
        <Lines lines={docModeLines} here={nowhere} page={page} at={at} label={t("menu.mode")} endChecks dropped quiet={at.quiet}
          // None of the modes asks anything of the page but to be taken.
          onDo={(act) => (setAt(null), void act({ page } as Parameters<typeof act>[0]))} onClose={() => (setAt(null), button.current?.focus())} />
      )}
    </span>
  );
}
