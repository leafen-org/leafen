import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { keepAppsList, keptAppsList, useAppsListReading } from "@/lib/appsChangedEvents";
import { fieldEnter } from "@/lib/fieldKeyBoundary";
import { asSaved } from "@/components/settings/settingsUnsaved";
import type { Session } from "@/types";
import { useSavedAsItGoes } from "../../../../shared-web/src/typedOver";
import { SettingField, SettingRowGroup } from "./AdministratorSettingRows";
import { readServerPlatformApps, SERVER_PLATFORM_APPS as LIST, setPlatformMail, type PlatformMail, type PlatformOverview } from "./platformAppsApi";
import { platformRefusalText } from "./platformRefusals";
import own from "./AdministratorSettingRows.module.css";

type Field = "perDay" | "contactName" | "contact";

/**
 * The mail apps on the app platform send, among the server's rules for apps:
 * how many go in a day for all of them, and whom the server says to ask — at
 * the end of an app's mail, where answers to it go, and to someone with no
 * account. Under the day's number stands what runs low, to raise it by: a
 * notice of it opens here. A field saves as it is left or goes, or with Enter; a refusal is said under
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
  // Each field's words as they were last sent: left and gone in one press, they go once.
  const sent = useRef<Partial<Record<Field, string>>>({});
  useSavedAsItGoes(() => { if (mail) for (const field of Object.keys(written) as Field[]) void save(field, mail); });
  if (!mail) return null;

  const shown = (field: Field) => written[field] ?? String(overview?.mail?.[field]);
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
    if (sent.current[field] === text) return;
    sent.current[field] = text;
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
    } finally {
      delete sent.current[field];
    }
  }

  const input = (field: Field, more: React.InputHTMLAttributes<HTMLInputElement>) => (
    <input value={shown(field)} disabled={disabled} data-app-mail={field} {...asSaved(written[field] === undefined)} {...more}
      onChange={(event) => setWritten((now) => ({ ...now, [field]: event.target.value }))}
      onBlur={() => void save(field, mail)}
      onKeyDown={(event) => {
        if (fieldEnter(event)) void save(field, mail);
      }} />
  );
  // What runs low, a line each: an app's half, what strangers set going of it, and what was left behind.
  const low = [
    ...(mail.near ?? []).flatMap((app) => [
      ...(app.most ? [t("apps.platform.mail.near", { app: app.name, sent: app.sent, most: app.most })] : []),
      ...(app.guests ? [t("apps.platform.mail.guestsFull", { app: app.name, count: app.guests })] : []),
    ]),
    ...(mail.left ? [t("apps.platform.mail.left", { count: mail.left })] : []),
  ];
  return (
    <SettingRowGroup title={t("apps.platform.mail.title")} description={mail.set ? undefined : t("apps.platform.mail.off")} data-app-mail-policy="" data-settings-part="app-mails">
      <SettingField title={t("apps.platform.mail.perDay")} error={errors.perDay} description={(
        <>{t("apps.platform.mail.perDayHelp", { sent: mail.sent })}{low.map((line) => <span key={line} className={own.low} data-app-mail-low="">{line}</span>)}</>
      )}>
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
