import { useId, useRef } from "react";
import { createRoot, type Root } from "react-dom/client";
import { useTranslation } from "react-i18next";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import type { LocationSaid } from "../../../../shared-web/src/appLocation";
import styles from "./AppApprovalDialog.module.css";

let host: HTMLDivElement | null = null;
let root: Root | null = null;
let asked = 0;
let line: Promise<unknown> = Promise.resolve();

/**
 * Leafen's window — never the app's frame — asking the person whether a page
 * plugin may know where they are (useAppLocation.ts). Several of them may
 * stand in one page: each is asked for by its name, one after another. `keep`
 * keeps the answer; "" where they closed it with none.
 */
export function askAppLocation(appName: string, keep: (on: boolean) => Promise<boolean>): Promise<LocationSaid> {
  const said = line.then(() => show(appName, keep));
  line = said.catch(() => undefined);
  return said;
}

function show(appName: string, keep: (on: boolean) => Promise<boolean>): Promise<LocationSaid> {
  if (!host || !host.isConnected) {
    host = document.createElement("div");
    host.dataset.appLocationHost = "";
    // Drawn over everything: nothing that hides the page outside a window keeps it hidden (ConfirmActionDialog.tsx).
    host.dataset.reactAriaTopLayer = "";
    document.body.append(host);
    root = createRoot(host);
  }
  return new Promise((resolve) => {
    let open = true;
    const answer = (choice: LocationSaid) => {
      if (!open) return;
      open = false;
      root?.render(null);
      resolve(choice);
    };
    root?.render(<AppLocationDialog key={++asked} appName={appName}
      onAnswer={(on) => { if (on === null) answer(""); else void keep(on).then((kept) => answer(kept ? on ? "yes" : "no" : ""), () => answer("")); }} />);
  });
}

function AppLocationDialog({ appName, onAnswer }: { appName: string; onAnswer(on: boolean | null): void }) {
  const { t } = useTranslation("common");
  const titleId = useId();
  const dialogRef = useRef<HTMLElement>(null);
  const declineRef = useRef<HTMLButtonElement>(null);
  const { zIndex } = useOverlayLayer(true, {
    kind: "alertdialog", ref: dialogRef, modalOwned: () => [dialogRef.current?.parentElement], restoreFocus: true,
    onEscape: () => onAnswer(null), initialFocus: declineRef,
  });
  return (
    <div className={styles.overlay} style={{ zIndex }}>
      <Backdrop className={styles.backdrop} onClick={() => onAnswer(null)} />
      <section ref={dialogRef} className={styles.dialog} role="alertdialog" aria-modal="true" aria-labelledby={titleId} data-app-location-dialog>
        <h2 id={titleId} className={styles.message}>{t("appHost.location.title", { app: appName })}</h2>
        <p className={styles.important}>{t("appHost.location.body")}</p>
        <p className={styles.important}>{t("appHost.location.back")}</p>
        <button type="button" className={styles.action} data-app-location-allow onClick={() => onAnswer(true)}>{t("appHost.location.allow")}</button>
        <button ref={declineRef} type="button" className={styles.action} data-app-location-decline onClick={() => onAnswer(false)}>
          {t("appHost.location.decline")}</button>
      </section>
    </div>
  );
}
