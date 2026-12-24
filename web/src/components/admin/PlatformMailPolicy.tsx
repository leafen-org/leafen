import { useState } from "react";
import { useTranslation } from "react-i18next";
import { keepAppsList, keptAppsList, useAppsListReading } from "@/lib/appsChangedEvents";
import { fieldEnter } from "@/lib/fieldKeyBoundary";
import type { Session } from "@/types";
import { SettingField, SettingRowGroup } from "./AdministratorSettingRows";
import { readServerPlatformApps, SERVER_PLATFORM_APPS as LIST, setPlatformMail, type PlatformMail, type PlatformOverview } from "./platformAppsApi";
import { platformRefusalText } from "./platformRefusals";
import own from "./AdministratorSettingRows.module.css";

type Field = "perDay" | "contactName" | "contact";

/**
 * The mail apps on the app platform send, among the server's rules for apps:
 * how many go in a day for all of them, and whom the server says to ask — at
 * the end of an app's mail, where answers to it go, and to someone with no
 * account. A field saves as it is left, or with Enter; a refusal is said under
 * it, with what was written still there. A server without the platform, or
 * from before its apps sent mail, has none of these.
 */
export function PlatformMailPolicy({ session, disabled }: { session: Session; disabled: boolean }) {
  const { t } = useTranslation("serverConsole");
  const [overview, setOverview] = useState<PlatformOverview | null | undefined>(() => keptAppsList<PlatformOverview | null>(session, LIST));
  const [written, setWritten] = useState<Partial<Record<Field, string>>>({});
  const [errors, setErrors] = useState<Partial<Record<Field, string>>>({});
  useAppsListReading<PlatformOverview | null>(session, LIST, readServerPlatformApps, setOverview);
  const mail = overview?.mail;
  if (!mail) return null;

  const shown = (field: Field) => written[field] ?? String(mail[field]);
  const say = (field: Field, error: string) => setErrors((now) => ({ ...now, [field]: error }));

  async function save(field: Field, kept: PlatformMail) {
    const text = shown(field).trim();
    if (written[field] === undefined) return;
    if (text === String(kept[field])) {
      setWritten((now) => ({ ...now, [field]: undefined }));
      say(field, "");
      return;
    }
    const count = Number(text);
    if (field === "perDay" && (!/^\d+$/u.test(text) || count > kept.most)) {
      say(field, t("apps.platform.mail.perDayWrong", { most: kept.most }));
      return;
    }
    say(field, "");
    try {
      const { mail: next } = await setPlatformMail(session, { [field]: field === "perDay" ? count : text });
      const list = keptAppsList<PlatformOverview | null>(session, LIST) ?? overview;
      if (list) {
        keepAppsList(session, LIST, { ...list, mail: next });
        setOverview({ ...list, mail: next });
      }
      // What was written since stays.
      setWritten((now) => (now[field]?.trim() === text ? { ...now, [field]: undefined } : now));
    } catch (failure) {
      say(field, platformRefusalText(failure, t, t("apps.changeFailed")));
    }
  }

  const input = (field: Field, more: React.InputHTMLAttributes<HTMLInputElement>) => (
    <input value={shown(field)} disabled={disabled} data-app-mail={field} {...more}
      onChange={(event) => setWritten((now) => ({ ...now, [field]: event.target.value }))}
      onBlur={() => void save(field, mail)}
      onKeyDown={(event) => {
        if (fieldEnter(event)) void save(field, mail);
      }} />
  );
  return (
    <SettingRowGroup title={t("apps.platform.mail.title")} description={mail.set ? undefined : t("apps.platform.mail.off")} data-app-mail-policy="">
      <SettingField title={t("apps.platform.mail.perDay")} description={t("apps.platform.mail.perDayHelp", { sent: mail.sent })} error={errors.perDay}>
        {input("perDay", { className: own.short, type: "number", min: 0, max: mail.most })}
      </SettingField>
      <SettingField title={t("apps.platform.mail.contactName")} description={t("apps.platform.mail.contactNameHelp")} error={errors.contactName}>
        {input("contactName", { maxLength: 200, autoComplete: "off" })}
      </SettingField>
      <SettingField title={t("apps.platform.mail.contact")} description={t("apps.platform.mail.contactHelp")} error={errors.contact}>
        {input("contact", { maxLength: 200, autoComplete: "off" })}
      </SettingField>
    </SettingRowGroup>
  );
}
