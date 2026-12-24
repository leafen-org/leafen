import { useState } from "react";
import { useTranslation } from "react-i18next";
import { listed } from "@/lib/sentenceGap";
import { ownWords } from "@/lib/textDirection";
import type { Session } from "@/types";
import { confirmAction } from "../ConfirmActionDialog";
import { PlatformAppHandDialog } from "./PlatformAppHandDialog";
import { PlatformAppManagedLog } from "./PlatformAppManagedLog";
import { takePlatformManagers, type PlatformManagers } from "./platformManagersApi";
import { platformRefusalText } from "./platformRefusals";
import type { PlatformApp } from "./platformAppsApi";
import styles from "./AdministratorApps.module.css";
import own from "./PlatformAppManagers.module.css";

/** Who manages an app someone else does, in a few words of its line; "" for one that is the administrators'. */
export function managedByText(managers: PlatformManagers | undefined, t: (key: string, values?: Record<string, unknown>) => string): string {
  if (!managers?.handed) return "";
  return managers.nobody ? t("apps.platform.managers.rowNobody")
    : t("apps.platform.managers.row", { names: listed((managers.people ?? []).filter((person) => !person.off).map((person) => person.name || person.email)) });
}

/**
 * Who manages an installed app, in its details: the server's administrators,
 * or the people it was passed on to, with the ways to pass it on, to change
 * who manages it and to manage it again, and what was done of it. An app
 * whose managers can none of them log in any more says that no one does.
 */
export function PlatformAppManagers({ session, app, disabled, onChanged }: {
  session: Session;
  app: PlatformApp & { managers: PlatformManagers };
  disabled: boolean;
  onChanged(managers: PlatformManagers): void;
}) {
  const { t } = useTranslation("serverConsole");
  const [open, setOpen] = useState<"" | "hand" | "log">("");
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState("");
  const { managers } = app;
  async function take() {
    if (!await confirmAction({ message: t("apps.platform.managers.takeConfirm", { name: app.name }), detail: t("apps.platform.managers.takeDetail"),
      confirmLabel: t("apps.platform.managers.take") })) return;
    setBusy(true);
    setFailed("");
    try {
      onChanged((await takePlatformManagers(session, app.id)).managers);
    } catch (failure) {
      setFailed(platformRefusalText(failure, t, t("apps.platform.managers.failed")));
    } finally {
      setBusy(false);
    }
  }
  const press = (name: string, label: string, run: () => void) => (
    <button type="button" className={`${styles.inlineLink} ${own.press}`} disabled={disabled || busy} data-platform-app-managers-press={name} onClick={run}>{label}</button>
  );
  const names = (managers.people ?? []).map((person) => person.off ? t("apps.platform.managers.off", { name: person.name || person.email }) : person.name || person.email);
  return (
    <span data-platform-app-managers={managers.handed ? managers.nobody ? "nobody" : "handed" : "administrators"}>
      {managers.handed ? names.length ? <span {...ownWords()}>{listed(names)}</span> : null : t("apps.platform.managers.administrators")}
      {managers.handed ? press("take", t("apps.platform.managers.take"), () => void take()) : null}
      {press("hand", t(managers.handed ? "apps.platform.managers.change" : "apps.platform.managers.hand"), () => setOpen("hand"))}
      {managers.handed || managers.at ? press("log", t("apps.platform.managers.logOpen"), () => setOpen("log")) : null}
      {managers.nobody ? <span className={styles.runError} role="note" style={{ display: "block" }}>{t("apps.platform.managers.nobody")}</span> : null}
      {failed ? <span className={styles.runError} role="alert" style={{ display: "block" }}>{failed}</span> : null}
      {open === "hand" ? (
        <PlatformAppHandDialog session={session} app={app} onClose={() => setOpen("")} onDone={(next) => { setOpen(""); onChanged(next); }} />
      ) : null}
      {open === "log" ? <PlatformAppManagedLog session={session} app={app} onClose={() => setOpen("")} /> : null}
    </span>
  );
}
