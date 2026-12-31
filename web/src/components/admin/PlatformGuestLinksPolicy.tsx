import { useState } from "react";
import { useTranslation } from "react-i18next";
import { announceAppsChanged, keepAppsList, keptAppsList, useAppsListReading } from "@/lib/appsChangedEvents";
import type { Session } from "@/types";
import { SettingSwitch } from "./AdministratorSettingRows";
import { readServerPlatformApps, SERVER_PLATFORM_APPS as LIST, setPlatformGuestBlock, type PlatformOverview } from "./platformAppsApi";
import { platformRefusalText } from "./platformRefusals";
import { asksAgainText } from "./platformAsksAgain";

/**
 * "모든 앱에서 계정 없는 사람 막기" among the server's rules for apps: while it is on no
 * app on the app platform lets anyone in with no account, whatever each app is set
 * to, which stays for when it is off again, which says how many people that
 * asks again. A press shows at once; the
 * server decides, and a refusal puts the switch back with the reason. A
 * server without the platform has no such rule.
 */
export function PlatformGuestLinksPolicy({ session, disabled }: { session: Session; disabled: boolean }) {
  const { t } = useTranslation("serverConsole");
  const [overview, setOverview] = useState<PlatformOverview | null | undefined>(() => keptAppsList<PlatformOverview | null>(session, LIST));
  const [pressed, setPressed] = useState<boolean | null>(null);
  const [error, setError] = useState("");
  useAppsListReading<PlatformOverview | null>(session, LIST, readServerPlatformApps, setOverview);
  if (!overview) return null;

  async function block(blocked: boolean) {
    setPressed(blocked);
    setError("");
    try {
      await setPlatformGuestBlock(session, blocked);
      const list = keptAppsList<PlatformOverview | null>(session, LIST) ?? overview;
      if (list) keepAppsList(session, LIST, { ...list, guestsBlocked: blocked });
      announceAppsChanged();
    } catch (failure) {
      setError(platformRefusalText(failure, t, t("apps.changeFailed")));
    } finally {
      setPressed(null);
    }
  }

  const on = pressed ?? overview.guestsBlocked, again = on ? asksAgainText("off", overview.guestBlockAsksAgain, t) : undefined;
  return (
    <SettingSwitch title={t("apps.platform.guestBlockTitle")} description={<>{t("apps.platform.guestBlockNote")}{again ? <><br /><span data-platform-asks-again={overview.guestBlockAsksAgain}>{again}</span></> : null}
      {error ? <><br /><span role="alert">{error}</span></> : null}</>}
      on={on} disabled={disabled || pressed !== null} onChange={(next) => void block(next)}
      control={{ "data-platform-guest-block": "" }} />
  );
}
