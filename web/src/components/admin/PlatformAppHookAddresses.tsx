import { useState } from "react";
import { useTranslation } from "react-i18next";
import { displayDateTime } from "@/lib/displayDate";
import { listed } from "@/lib/sentenceGap";
import { ownWords } from "@/lib/textDirection";
import type { Session } from "@/types";
import { confirmAction } from "../ConfirmActionDialog";
import { SettingSwitch } from "./AdministratorSettingRows";
import { changePlatformHookAddresses, type PlatformConnections, type PlatformHookAddress, type PlatformHookAddresses } from "./platformAppsApi";
import styles from "./AdministratorApps.module.css";
import own from "./PlatformAppAddresses.module.css";

/**
 * The webhooks of other services people gave an app to send to
 * (docs/platform-apps.md "Webhooks people give the app"): who gave each,
 * the host it goes to and never its address, which is its own secret; one or
 * all of them taken back, and whether only administrators add any.
 */
export function PlatformAppHookAddresses({ session, appId, hooks, busy, onChange }: {
  session: Session;
  appId: string;
  hooks: PlatformHookAddresses;
  busy: boolean;
  /** Runs a change and shows what stands after it: "" once done, or why it isn't. */
  onChange(change: () => Promise<PlatformConnections>, line: string): Promise<string>;
}) {
  const { t } = useTranslation(["serverConsole", "common"]);
  const [refused, setRefused] = useState("");
  const { addresses } = hooks;

  async function change(asked: Parameters<typeof changePlatformHookAddresses>[2]) {
    setRefused(await onChange(() => changePlatformHookAddresses(session, appId, asked), "apps.platform.hookAddresses.failed"));
  }

  async function remove(hook: PlatformHookAddress) {
    if (await confirmAction({ message: t("apps.platform.hookAddresses.removeConfirm", { name: hook.name }), detail: t("apps.platform.hookAddresses.removeConfirmDetail"),
      confirmLabel: t("apps.platform.hookAddresses.remove"), danger: true })) await change({ remove: hook.id });
  }

  async function removeAll() {
    if (await confirmAction({ message: t("apps.platform.hookAddresses.removeAllConfirm", { count: addresses.length }), detail: t("apps.platform.hookAddresses.removeConfirmDetail"),
      confirmLabel: t("apps.platform.hookAddresses.removeAll"), danger: true })) await change({ removeAll: true });
  }

  const about = (hook: PlatformHookAddress) => [
    ...(hook.list ? [hook.list] : []),
    hook.by ? t("apps.platform.hookAddresses.addedBy", { name: hook.by, date: displayDateTime(hook.added) }) : t("apps.platform.hookAddresses.added", { date: displayDateTime(hook.added) }),
    t(hook.used ? "apps.platform.hookAddresses.used" : "apps.platform.hookAddresses.unused", { date: hook.used ? displayDateTime(hook.used) : "" }),
  ].join(" · ");

  return (
    <section className={own.list} data-platform-app-hook-addresses aria-label={t("apps.platform.hookAddresses.title")}>
      <h3 className={styles.permissionsTitle}>{t("apps.platform.hookAddresses.title")}</h3>
      {/* A version that asks for none any more sends to none of those there: they are to be removed alone. */}
      {hooks.lists.length ? (
        <>
          <p className={`${styles.note} ${own.told}`}>{t("apps.platform.hookAddresses.note", { names: listed(hooks.lists) })}</p>
          <SettingSwitch title={t("apps.platform.hookAddresses.administrators")} description={t("apps.platform.hookAddresses.administratorsMeta")} on={hooks.administrators}
            disabled={busy} onChange={(administrators) => void change({ administrators })} control={{ "data-platform-app-hook-administrators": "" }} />
        </>
      ) : <p className={styles.note}>{t("apps.platform.hookAddresses.unasked")}</p>}
      {addresses.length ? null : <p className={styles.note}>{t("apps.platform.hookAddresses.none")}</p>}
      {addresses.map((hook) => (
        <div key={hook.id} className={own.line} data-platform-app-hook-address={hook.id}>
          <span className={styles.secretName}>
            <strong {...ownWords()}>{hook.name}</strong>
            <span dir="ltr" className={own.address}>{hook.host}</span>
            <span {...ownWords()}>{about(hook)}</span>
            {hook.stopped ? <span className={styles.unreadable}>{t(`apps.platform.hookAddresses.stopped.${hook.stopped}`, { date: hook.until ? displayDateTime(hook.until) : "" })}</span> : null}
          </span>
          <button type="button" className={`${styles.secondary} ${own.last}`} disabled={busy} onClick={() => void remove(hook)}
            aria-label={t("apps.platform.hookAddresses.removeNamed", { name: hook.name })}>{t("apps.platform.hookAddresses.remove")}</button>
        </div>
      ))}
      {refused ? <p className={styles.error} role="alert">{refused}</p> : null}
      {addresses.length > 1 ? (
        <button type="button" className={`${styles.secondary} ${own.add}`} disabled={busy} data-platform-app-hook-remove-all onClick={() => void removeAll()}>
          {t("apps.platform.hookAddresses.removeAll")}
        </button>
      ) : null}
    </section>
  );
}
