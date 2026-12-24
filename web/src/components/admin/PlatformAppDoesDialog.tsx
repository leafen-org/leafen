import { useEffect, useId, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import type { Session } from "@/types";
import { seen } from "../../../../shared-web/src/askedWords";
import { ReadFailed } from "../ReadFailed";
import { PlatformAppAsks } from "./PlatformAppAsks";
import { readPlatformAsked, type PlatformApp, type PlatformInstalledAsks } from "./platformAppsApi";
import { platformRefusalText } from "./platformRefusals";
import styles from "./AdministratorApps.module.css";
import own from "./PlatformAppReview.module.css";

/**
 * All an installed app does, line by line as its review said it — the same
 * lines, drawn by the same words, so none is told only as it is installed —,
 * what is off now said beside it.
 */
export function PlatformAppDoesDialog({ session, app, onClose }: { session: Session; app: Pick<PlatformApp, "id" | "name">; onClose(): void }) {
  const { t } = useTranslation(["serverConsole", "common"]);
  const titleId = useId();
  const overlayRef = useRef<HTMLDivElement>(null);
  const dialogRef = useRef<HTMLElement>(null);
  const closeRef = useRef<HTMLButtonElement>(null);
  const [asked, setAsked] = useState<PlatformInstalledAsks | null>(null);
  const [failed, setFailed] = useState("");
  const [turn, setTurn] = useState(0);
  const { zIndex } = useOverlayLayer(true, { kind: "dialog", ref: dialogRef, modalOwned: () => [overlayRef.current], onEscape: onClose, initialFocus: closeRef });
  useEffect(() => {
    const controller = new AbortController();
    setFailed("");
    readPlatformAsked(session, app.id, controller.signal).then(setAsked, (failure: unknown) => {
      if (!controller.signal.aborted) setFailed(platformRefusalText(failure, t, t("apps.platform.doesFailed")));
    });
    return () => controller.abort();
  }, [app.id, session, t, turn]);
  const why = asked?.uses.filter((use) => use.why) ?? [];
  return createPortal(
    <div ref={overlayRef} className={styles.overlay} style={{ zIndex }} data-platform-app-does>
      <Backdrop className={styles.backdrop} onClick={onClose} />
      <section ref={dialogRef} className={styles.dialog} role="dialog" aria-modal="true" aria-labelledby={titleId} aria-busy={!asked && !failed || undefined}>
        <h2 id={titleId} className={styles.dialogTitle}>{t("apps.platform.doesTitle", { name: app.name })}</h2>
        <p className={styles.note}>{t("apps.platform.doesLead")}</p>
        {asked ? (
          <div className={own.details}>
            <PlatformAppAsks id={asked.id} asks={asked.asks} uses={asked.uses} />
            {why.length ? (
              <section className={own.group}>
                <h3 className={styles.permissionGroupTitle}>{t("apps.platform.askMaker")}</h3>
                {why.map((use) => <p key={use.service} className={own.maker} dir="auto">{seen(use.why ?? "")}</p>)}
              </section>
            ) : null}
          </div>
        ) : null}
        {failed ? <ReadFailed message={failed} onRetry={() => setTurn((value) => value + 1)} /> : null}
        <div className={styles.dialogActions}>
          <button ref={closeRef} type="button" className={styles.primary} onClick={onClose}>{t("common:actions.close")}</button>
        </div>
      </section>
    </div>,
    document.body,
  );
}
