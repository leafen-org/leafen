import { useEffect, useId, useRef, useState } from "react";
import { useTranslation } from "react-i18next";

import type { Session } from "../../types";
import { ReadFailed } from "@/components/ReadFailed";
import { driveVaultFile, listDriveVaults, type DriveVault, type DriveVaults } from "./driveVaults";
import styles from "./ToolImportWindow.module.css";

// Above the screen of the card that moves Obsidian vaults, while the drive
// answers: the vaults in the person's drive, each a choice. The one pressed
// shows chosen at once, its folder comes from the drive as a ZIP, and the
// window hands it to the card's screen, which reads it as a ZIP the person
// chose (onHand). Every vault the drive holds is a choice, the list scrolling
// when they are many; vaults whose folder couldn't be read are counted under
// it, with a way to read the list again. Nothing shows while the drive holds
// no vault.

export function DriveVaultChoices({ session, chosen, onHand }: {
  session: Session;
  /** The vault the screen was handed last, by its folder's ID. */
  chosen: string;
  onHand(vault: DriveVault, file: File): void;
}) {
  const { t } = useTranslation("importDialog");
  const labelId = useId();
  const [listed, setListed] = useState<DriveVaults | null>(null);
  const [listFailed, setListFailed] = useState(false);
  const [listTurn, setListTurn] = useState(0);
  const [getting, setGetting] = useState<{ vault: DriveVault; failed: boolean } | null>(null);
  const fetching = useRef<AbortController | null>(null);
  useEffect(() => {
    const controller = new AbortController();
    setListFailed(false);
    listDriveVaults(session, controller.signal).then(setListed, () => { if (!controller.signal.aborted) setListFailed(true); });
    return () => controller.abort();
  }, [listTurn, session]);
  // A vault still coming when the window closes isn't waited for.
  useEffect(() => () => fetching.current?.abort(), []);

  const readAgain = () => setListTurn((turn) => turn + 1);
  if (listFailed) return <ReadFailed message={t("tools.driveVaultsFailed")} onRetry={readAgain} />;
  if (!listed || !listed.vaults.length && !listed.unread) return null;
  const { vaults, unread } = listed;
  const pick = (vault: DriveVault) => {
    fetching.current?.abort();
    const controller = new AbortController();
    fetching.current = controller;
    setGetting({ vault, failed: false });
    driveVaultFile(session, vault, controller.signal).then((file) => {
      if (controller.signal.aborted) return;
      setGetting(null);
      onHand(vault, file);
    }, () => { if (!controller.signal.aborted) setGetting({ vault, failed: true }); });
  };
  const pressed = getting?.vault.id ?? chosen;
  return (
    <section className={styles.vaults} aria-labelledby={labelId} data-drive-vaults>
      <span id={labelId} className={styles.vaultsLabel}>{t("tools.driveVaults")}</span>
      {vaults.length ? <div className={styles.vaultChoices} data-drive-vault-count={vaults.length}>
        {vaults.map((vault) => (
          <button key={vault.id} type="button" className={styles.vaultChoice} aria-pressed={pressed === vault.id}
            onClick={() => pick(vault)} data-drive-vault={vault.name}>
            {vault.name}
          </button>
        ))}
      </div> : null}
      {unread ? <ReadFailed message={t("tools.driveVaultsUnread", { count: unread })} onRetry={readAgain} /> : null}
      {getting ? (
        <p className={styles.note} role="status" data-tone={getting.failed ? "error" : undefined}>
          {t(getting.failed ? "tools.driveVaultFailed" : "tools.driveVaultGetting", { name: getting.vault.name })}
        </p>
      ) : null}
    </section>
  );
}
