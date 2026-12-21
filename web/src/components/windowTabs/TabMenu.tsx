import { useRef, type KeyboardEvent } from "react";
import { useTranslation } from "react-i18next";
import { placeAtPoint, popoverPlacementStyle, usePopoverPlacement } from "@/lib/popoverPlacement";
import type { TabMenuDoes, TabMenuLine } from "@/lib/windowTabs/menuLines";
import css from "./TabMenus.module.css";

/** A tab's menu drawn by the page, for a window that draws none of its own (TabOverlays). */
export function TabMenu({ name, parts, at, run, onClose }: {
  name: string;
  parts: readonly TabMenuLine[][];
  at: { x: number; y: number; opener: HTMLElement };
  run(does: TabMenuDoes): void;
  onClose(): void;
}) {
  const { t } = useTranslation("windowTabs");
  const ref = useRef<HTMLDivElement>(null);
  const placement = usePopoverPlacement(ref, (size, viewport) => placeAtPoint({ x: at.x, y: at.y, contextElement: at.opener, pressed: true }, size, viewport),
    [at.x, at.y], undefined, { kind: "menu", onEscape: onClose, onOutsidePress: onClose, initialFocus: ref });
  const step = (event: KeyboardEvent<HTMLDivElement>) => {
    const by = event.key === "ArrowDown" ? 1 : event.key === "ArrowUp" ? -1 : 0;
    if (!by) return;
    event.preventDefault();
    const all = [...(ref.current?.querySelectorAll<HTMLButtonElement>("button:not(:disabled)") ?? [])];
    const now = all.indexOf(document.activeElement as HTMLButtonElement);
    all[now < 0 ? (by > 0 ? 0 : all.length - 1) : (now + by + all.length) % all.length]?.focus();
  };
  return (
    <div ref={ref} className={css.menu} role="menu" tabIndex={-1} aria-label={t("menuOf", { name })}
      style={popoverPlacementStyle(placement)} onKeyDown={step} onContextMenu={(event) => event.preventDefault()}>
      {parts.map((lines, part) => (
        <div key={part} role="group" className={css.part}>
          {lines.map((line) => (
            <button key={line.does} type="button" role="menuitem" className={css.line} disabled={line.off}
              onClick={() => {
                onClose();
                run(line.does);
              }}>
              <span>{t(line.does)}</span>
              {line.keys ? <kbd className={css.keys}>{line.keys}</kbd> : null}
            </button>
          ))}
        </div>
      ))}
    </div>
  );
}
