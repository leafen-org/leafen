import { useEffect, useRef, useState, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import { ChevronDown, ChevronUp } from "@/icons/leafen";
import { countText, ownDigits } from "@/lib/i18n";
import styles from "./PageHistoryChangeNav.module.css";

// A box of deleted content is one change.
// A moved block's line where it stood is one too (PageHistoryMovedFrom).
const CHANGE_SELECTOR = '[data-history-changed="true"], [data-history-row-change], [data-history-removed], [data-history-moved-from]';

/** Whether a marked change is the one chosen in the list: the title, a database's row, or a block, marked itself or in a box of deleted content. */
function isChosen(change: HTMLElement | undefined, chosen: string): boolean {
  if (!change || !chosen) return false;
  if (chosen === "title") return change.tagName === "H1";
  const held = chosen.startsWith("row:") ? `[data-history-row="${CSS.escape(chosen.slice(4))}"]` : `[data-history-block="${CSS.escape(chosen)}"]`;
  return change.matches(held) || Boolean(change.querySelector(held));
}

/**
 * The pill at the foot of a version's preview that steps through what the
 * version changed: "2 / 3개 변경 사항", up and
 * down round and round, and only the change it is on outlined. It starts on
 * the first, and goes to the one chosen in the version's list of changes —
 * once it is marked, where a long page is still read on to it — rather than
 * back to the first as the marks come.
 */
export function PageHistoryChangeNav({ canvasRef, versionKey, chosen = "", chosenKey = "" }: {
  canvasRef: RefObject<HTMLElement | null>;
  /** Changes when another version's preview shows. */
  versionKey: string;
  /** Where the change chosen in the list shows: "title", "row:" and a row's ID, or a block's ID; "" for none, as where there is no list. */
  chosen?: string;
  /** Changes as another change is chosen, of the same block too. */
  chosenKey?: string;
}) {
  const { t } = useTranslation("updatesPanel");
  const [{ count, index }, setAt] = useState({ versionKey, count: 0, index: 0 });
  // Stepped by its buttons since a change was chosen: it goes where they lead.
  const stepped = useRef(false);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    stepped.current = false;
    const read = (anew: boolean) => {
      const changes = [...canvas.querySelectorAll<HTMLElement>(CHANGE_SELECTOR)];
      setAt((held) => {
        const same = held.versionKey === versionKey && held.count === changes.length;
        if (same && !anew) return held;
        const at = changes.findIndex((change) => isChosen(change, chosen));
        return { versionKey, count: changes.length, index: at >= 0 ? at : same ? held.index : 0 };
      });
    };
    read(true);
    // A mark comes and goes with its element or its attribute: the same
    // version shown again from its bookmark keeps its rows, unmarked.
    const observer = new MutationObserver(() => read(false));
    observer.observe(canvas, {
      childList: true, subtree: true, attributes: true, attributeFilter: ["data-history-changed", "data-history-row-change", "data-history-removed", "data-history-moved-from"],
    });
    return () => observer.disconnect();
  }, [canvasRef, chosen, chosenKey, versionKey]);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    canvas.querySelectorAll("[data-history-current-change]").forEach((held) => held.removeAttribute("data-history-current-change"));
    const changes = [...canvas.querySelectorAll<HTMLElement>(CHANGE_SELECTOR)];
    changes.forEach((change, position) => {
      change.toggleAttribute("data-history-current-change", position === index);
    });
    // The chosen change not marked yet stays in view where its card led.
    if (!chosen || stepped.current || isChosen(changes[index], chosen)) changes[index]?.scrollIntoView({ block: "nearest" });
  }, [canvasRef, chosen, count, index, versionKey]);

  if (count === 0) return null;
  const step = (by: number) => {
    stepped.current = true;
    setAt((held) => ({ ...held, index: (held.index + by + held.count) % held.count }));
  };
  // The count in the language's own digits and the change it is on in Western
  // ones.
  const label = ownDigits(t("versions.changeCount", { current: "\uE000", count })).replace("\uE000", countText(index + 1));
  return (
    <div className={styles.nav} data-history-change-nav>
      <span className={styles.label}>{label}</span>
      <button type="button" className={styles.step} aria-label={t("versions.previousChange")} onClick={() => step(-1)}>
        <ChevronUp size="tiny" aria-hidden="true" />
      </button>
      <button type="button" className={styles.step} aria-label={t("versions.nextChange")} onClick={() => step(1)}>
        <ChevronDown size="tiny" aria-hidden="true" />
      </button>
      <span className={styles.announce} aria-live="polite">{t("versions.changeOf", { current: countText(index + 1), count })}</span>
    </div>
  );
}
