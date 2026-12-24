// Tools › Check accessibility, a side sheet: what the engine finds that someone who can't see the file, or reads it by a
// screen reader, would miss (menus/accessChecks.ts), each at its place. Pressed, a finding is gone to; one that a single
// change mends has that beside it, and the file is looked through again after.
import { useCallback, useEffect, useState } from "react";
import { CheckCircleIcon, CloseIcon, RefreshIcon } from "@leafen/shared-web/icons";
import type { Kind } from "./engine";
import { together, type Call } from "./engineCalls";
import { t } from "./i18n";
import { findingsOf, type Finding } from "./menus/accessChecks";
import { keysToPanel } from "./PanelParts";
import { saidOf } from "./refusals";
import "./linked-objects.css";

type Engine = (command: string, params?: object) => Promise<unknown>;

export function AccessPanel({ kind, engine, ran, onClose }: { kind: Kind; engine: Engine; ran: () => void; onClose: () => void }) {
  const [found, setFound] = useState<Finding[] | null>(null);
  const [failed, setFailed] = useState("");
  const read = useCallback(() => findingsOf(kind, engine).then((findings) => (setFailed(""), setFound(findings)), (error: unknown) => setFailed(saidOf(error))), [kind, engine]);
  useEffect(() => (keysToPanel(), void read()), [read]);
  const run = (calls: Call[]) => together({ execute: engine }, calls).then(ran, (error: unknown) => setFailed(saidOf(error)));
  return (
    <aside className="comments sheet-panel linked-objects" aria-label={t("tools.accessibility")}>
      <div className="comments-head">
        <CheckCircleIcon size={20} />
        <h2>{t("tools.accessibility")}</h2>
        <button className="round small" aria-label={t("linked.refresh")} title={t("linked.refresh")} onClick={() => (setFound(null), void read())}><RefreshIcon /></button>
        <button className="round small" aria-label={t("theme.closeSheet")} title={t("theme.closeSheet")} onClick={onClose}><CloseIcon /></button>
      </div>
      {failed && <p role="alert">{failed}</p>}
      {found && !found.length ? <div className="linked-none"><p>{t("check.accessible")}</p></div> : (
        <div className="linked-list">
          {found?.map(({ said, where, go, mend }, at) => (
            <div key={at} className="linked-card" role="button" tabIndex={0} onClick={() => void run(go)}
              onKeyDown={(event) => event.key === "Enter" && event.target === event.currentTarget && void run(go)}>
              <span className="linked-words check-words">{said}{where && <small data-own-words>{where}</small>}</span>
              {mend && <button type="button" className="pill text" onClick={(event) => (event.stopPropagation(), void run(mend.calls).then(read))}>{t(mend.label)}</button>}
            </div>
          ))}
        </div>
      )}
    </aside>
  );
}
