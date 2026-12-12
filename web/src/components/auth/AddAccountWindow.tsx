import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import styles from "@/components/AuthGate.module.css";
import { AddServerAccountDialog } from "@/components/sidebar/AddServerAccountDialog";
import { useOverlayLayer } from "@/lib/overlayLayer";
import { useProductToast } from "@/lib/productToast";
import { useWindowBesideProduct } from "@/lib/windowsBesideProduct";
import { endAddingAccount, listServerAccounts } from "@/lib/serverAccounts";
import type { Session } from "@/types";
import { AuthGate } from "./AuthGate";

/**
 * "내 다른 계정 추가": another account signs in on
 * this server, this one staying signed in, or, by the link under it, one on
 * another server. An account signed in here already that signs in again is
 * the one opened, and a notice says it was already here. What the product
 * opens by itself meanwhile, the first run's steps among them, waits for it
 * (windowsBesideProduct.ts).
 */
export function AddAccountWindow({ onSession }: { onSession: (session: Session) => void }) {
  const { t } = useTranslation("sidebar");
  const { notify } = useProductToast();
  const [otherServer, setOtherServer] = useState(false);
  // The accounts signed in on this server as the window opens.
  const [signedInBefore] = useState(() => new Set(listServerAccounts().map((account) => account.userId)));
  const dialog = useRef<HTMLDivElement>(null);
  useWindowBesideProduct(true);
  const { zIndex } = useOverlayLayer(true, { kind: "dialog", ref: dialog, modalOwned: () => [dialog.current?.parentElement],
    onEscape: endAddingAccount });
  return (
    <div className={styles.addAccountBackdrop} style={{ zIndex }} role="presentation" onMouseDown={(event) => {
      if (event.target === event.currentTarget) endAddingAccount();
    }}>
      <div ref={dialog} className={styles.addAccountWindow} role="dialog" aria-modal="true" aria-labelledby="add-account-title">
        <AuthGate addingAccount inWindow onSession={(session) => {
          if (signedInBefore.has(session.user.id)) notify(t("profiles.alreadySignedIn"));
          onSession(session);
        }} />
        <div className={styles.addAccountOtherServer}>
          <button className={styles.linkButton} type="button" onClick={() => setOtherServer(true)}>
            {t("profiles.addTitle")}
          </button>
        </div>
        <button className={styles.addAccountCancel} type="button" onClick={endAddingAccount}>{t("profiles.cancel")}</button>
      </div>
      {otherServer ? <AddServerAccountDialog onClose={() => setOtherServer(false)} /> : null}
    </div>
  );
}
