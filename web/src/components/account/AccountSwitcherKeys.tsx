import { useCallback, useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { request } from "@/apiTransport";
import type { SwitcherKey, SwitcherKeyList } from "@/authWire.generated";
import { loadSession } from "@/lib/authSessionStore";
import { sessionDevice } from "./AccountDevicesSection";
import { styles } from "./accountSettingsStyles";
import { displayDate } from "@/lib/displayDate";

function hostOf(origin: string): string {
  try {
    return new URL(origin).host;
  } catch {
    return origin;
  }
}

/**
 * The other servers' pages that list this account's workspaces here, on each
 * of the person's devices — this one's first, then by when they last asked —
 * each with its device, when it was allowed and last asked, and taken back
 * with one button, which leaves the other devices' as they are. One given
 * before its device was kept names none. The pages of several servers hand
 * the keys they hold on to each other, which the panel says where it lists
 * more than one server's: taking back one page's cuts off no server.
 */
export function AccountSwitcherKeys({ onSettled }: { onSettled?: () => void } = {}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const [list, setList] = useState<SwitcherKeyList | null>(null);
  const [busy, setBusy] = useState("");
  const refresh = useCallback(() => {
    const signedIn = loadSession();
    if (!signedIn) {
      onSettled?.();
      return;
    }
    void request<SwitcherKeyList>("/account/switcher-keys", {}, signedIn).then(setList, () => setList(null))
      .finally(() => onSettled?.());
  }, [onSettled]);
  useEffect(refresh, [refresh]);
  if (!list || (list.keys.length === 0 && list.enabled)) return null;
  const when = (time: number) => displayDate(time);
  const lastAsked = (key: SwitcherKey) => key.usedAt || key.createdAt;
  const keys = [...list.keys].sort((left, right) => Number(right.here) - Number(left.here) || lastAsked(right) - lastAsked(left));
  return (
    <div className={styles.securityPanel} data-account-switcher-keys>
      <div className={styles.organizationMeta}>{t("switcherKeysTitle")}</div>
      {list.enabled ? null : <div className={styles.organizationMeta}>{t("switcherKeysOff")}</div>}
      {new Set(keys.map((key) => key.holder)).size > 1 ? <div className={styles.organizationMeta} data-switcher-keys-shared>{t("switcherKeysShared")}</div> : null}
      {keys.map((key) => (
        <div key={key.id} className={styles.securityRow} data-switcher-key={key.holder} data-switcher-key-here={key.here || undefined}>
          <div>
            <strong data-address>{hostOf(key.holder)}</strong>
            <span title={key.userAgent || undefined}>{[
              key.here ? t("thisDevice") : "",
              sessionDevice(key.userAgent)?.name ?? "",
              key.usedAt ? t("switcherKeysUsed", { allowed: when(key.createdAt), used: when(key.usedAt) }) : t("switcherKeysAllowed", { allowed: when(key.createdAt) }),
            ].filter(Boolean).join(" · ")}</span>
          </div>
          <div className={styles.sectionActions}>
            <button type="button" className={styles.secondaryButton} disabled={busy === key.id} onClick={() => {
              const signedIn = loadSession();
              if (!signedIn) return;
              setBusy(key.id);
              void request(`/account/switcher-keys/${encodeURIComponent(key.id)}`, { method: "DELETE" }, signedIn)
                .finally(() => { setBusy(""); refresh(); });
            }}>
              {t("switcherKeysRevoke")}
            </button>
          </div>
        </div>
      ))}
    </div>
  );
}
