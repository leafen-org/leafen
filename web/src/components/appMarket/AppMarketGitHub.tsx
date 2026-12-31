import { useRef, useState, type FormEvent } from "react";
import { useTranslation } from "react-i18next";
import dialogs from "@/components/settings/DeveloperSettings.module.css";
import { AppOutsideNote } from "./AppOutsideNote";
import { SettingsFormDialog } from "@/components/settings/SettingsFormDialog";
import panels from "./AppMarketPanels.module.css";

/**
 * "GitHub 주소로 설치", from the market's "⋯": the address of an app's
 * release on GitHub — "owner/name", or the address of its repository, a
 * release or its package — read for its review in a window over this one,
 * which stays with its address until the review comes: one that couldn't be
 * read is put right here. What an app from outside the lists means is said
 * before it is read: Leafen hasn't reviewed it, a list's revocation reaches
 * it only through its key or package, and it updates only when installed
 * again.
 */
export function AppMarketGitHub({ plugin, onRead, onClose }: { plugin: boolean; onRead(address: string): void; onClose(): void }) {
  const { t } = useTranslation(["serverConsole", "common"]);
  const fieldRef = useRef<HTMLInputElement>(null);
  const [address, setAddress] = useState("");

  function read(event: FormEvent) {
    event.preventDefault();
    if (address.trim()) onRead(address.trim());
  }

  return (
    <SettingsFormDialog title={t("apps.market.github.title")} busy={false} initialFocus={fieldRef} onClose={onClose}>
      <form className={dialogs.dialogBody} onSubmit={read} data-market-github>
        <label className={dialogs.field}>
          <span className={dialogs.fieldLabel}>{t("apps.market.github.address")}</span>
          <input ref={fieldRef} type="text" value={address} placeholder="owner/name" spellCheck={false} autoComplete="off"
            onChange={(event) => setAddress(event.target.value)} data-market-github-address />
          <span className={dialogs.fieldNote}>{t("apps.market.github.addressNote")}</span>
        </label>
        <AppOutsideNote plugin={plugin} className={panels.outsideNote} />
        <div className={dialogs.dialogActions}>
          <button type="button" className={dialogs.cancel} onClick={onClose}>{t("common:actions.cancel")}</button>
          <button type="submit" className={dialogs.primary} disabled={!address.trim()} data-market-github-read>
            {t("apps.market.github.read")}</button>
        </div>
      </form>
    </SettingsFormDialog>
  );
}
