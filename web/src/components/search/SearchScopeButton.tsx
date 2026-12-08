import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { GlobeIcon } from "@/icons/leafen";
import { IconTipButton } from "@/components/IconTipButton";
import type { SearchScope } from "./searchScope";
import styles from "./SearchScope.module.css";

// A finger held on the globe this long says what it does, as a pointer resting on it does; the press then turns nothing.
const HOLD_MS = 500;
const SAID_MS = 1800;

/**
 * The search window's globe, "모든 워크스페이스", left of the preview's
 * button and turned as it is (searchScope.ts): blue while the search looks in
 * every workspace the person reaches, gray while it keeps to the one open. A
 * wide window names it beside the globe; a narrow one and a phone, where it
 * stands between the field and "취소하기", show the globe alone, its words
 * in its tip. A teamspace or a page chosen keeps the search to the workspace
 * open: the globe stays on and its tip says the filter keeps it there. None
 * for a person with one workspace.
 */
export function SearchScopeButton({ scope }: { scope: SearchScope }) {
  const { t } = useTranslation(["searchDialog"]);
  const [said, setSaid] = useState<string | null>(null);
  const hold = useRef(0), held = useRef(false);
  useEffect(() => () => window.clearTimeout(hold.current), []);
  useEffect(() => {
    if (!said) return;
    const timer = window.setTimeout(() => setSaid(null), SAID_MS);
    return () => window.clearTimeout(timer);
  }, [said]);
  if (!scope.several) return null;
  const tip = t(scope.narrowed ? "searchDialog:scope.narrowed" : "searchDialog:scope.tip");
  const letGo = () => window.clearTimeout(hold.current);
  return (
    <IconTipButton label={t("searchDialog:scope.label")} tip={tip} said={said} placement="bottom" className={styles.globe}
      aria-pressed={scope.all} data-search-scope={scope.narrowed ? "narrowed" : scope.all ? "all" : "open"}
      onPointerDown={(event) => {
        held.current = false;
        letGo();
        if (event.pointerType === "touch") hold.current = window.setTimeout(() => { held.current = true; setSaid(tip); }, HOLD_MS);
      }}
      onPointerUp={letGo} onPointerCancel={letGo} onPointerLeave={letGo}
      onContextMenu={(event) => { if (held.current) event.preventDefault(); }}
      onClick={() => {
        if (held.current) held.current = false;
        else scope.toggle();
      }}>
      <GlobeIcon size="regular" aria-hidden="true" />
      <span className={styles.label} aria-hidden="true">{t("searchDialog:scope.label")}</span>
    </IconTipButton>
  );
}
