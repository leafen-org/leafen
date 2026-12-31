import { useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import type { AccountLanguagePreference } from "@/authWire.generated";
import { AppSelect } from "@/components/AppSelect";
import { confirmAction } from "@/components/ConfirmActionDialog";
import { currentLanguagePreference, setLanguagePreference } from "@/i18n";
import { languageChoices } from "@/i18n/languages";
import { createAccountLanguageService } from "@/lib/accountLanguageService";
import { isPhoneApp } from "@/lib/packagedOrigins";
import { userErrorText, writeUncertainMark } from "@/lib/settingsErrors";
import { useShownChanges } from "@/lib/shownChanges";
import { showInScreen } from "@/lib/scrollStartBeforePaint";
import type { Session } from "@/types";
import { styles } from "./accountSettingsStyles";

/**
 * The language the account reads, which every service of Leafen's speaks: a
 * row of the preferences (AccountPreferences.tsx) and of the account's own
 * page (AccountLanguageSection). A choice shows as it is made and goes to the
 * server behind it; `onRefused` hears of one put back, and of nothing ("") as
 * the next is made. The phone app has none: its language follows the device
 * (i18n/index.ts).
 */
export function AccountLanguageRow({ session, onRefused, autoFocus }: {
  session: Session;
  onRefused: (error: string) => void;
  autoFocus?: boolean;
}) {
  const { t, i18n } = useTranslation("workspaceSettingsDialog");
  const [language, setLanguage] = useState(() => currentLanguagePreference(session.user.id));
  // The language changed elsewhere — by an agent, in another tab — moves the
  // page to it (useAccountLanguageFollow), and the field follows it, not
  // only the words around it (2026-12-02: it said the old one till reopened).
  useEffect(() => { setLanguage(currentLanguagePreference(session.user.id)); }, [i18n.resolvedLanguage, session.user.id]);
  const pending = useShownChanges<{ language: string }>();
  const languages = useMemo(() => languageChoices(i18n.language), [i18n.language]);

  async function change(next: string) {
    const name = next === "system" ? t("languageSystem") : languages.find((option) => option.value === next)?.label ?? next;
    // Asks first: the whole app starts again in it. Its
    // Korean writes "…로" after a language's name; the system
    // option, Leafen's own, has a line of its own ("시스템 설정으로").
    const confirmed = await confirmAction({
      message: t("languageChangeConfirm", { language: name, context: next === "system" ? "system" : undefined }),
      confirmLabel: t("languageChangeAction"),
      cancelLabel: t("common:actions.cancel"),
      danger: true,
    });
    if (!confirmed) return;
    onRefused("");
    void pending.change({ language: next }, async () => {
      await createAccountLanguageService(session).save(next as AccountLanguagePreference);
      setLanguage(next);
      setLanguagePreference(next, session.user.id);
    }, "language").catch((error: unknown) => onRefused(userErrorText(error, t("settingsErrors:requestFailed"))));
  }

  if (isPhoneApp()) return null;
  return (
    <div className={styles.securityRow}>
      <div className={styles.securityInstruction}>
        <strong>{t("languageField")}</strong>
        <span>{t("languageDescription")}</span>
      </div>
      {/* The language list: 240px from the select's left edge, a
          scrollbar that takes room inside it (MenuSelect's settings
          list), past the settings window's right one where it runs out
          (1440 window: 1163.5–1403.5 beside a window ending at 1368),
          right on the button's edge (2026-11-14: 178..684 under
          150..178). */}
      <AppSelect look="setting" menuWidth={240} menuAlign="start" menuGap={0} unmarked autoFocus={autoFocus}
        aria-label={t("languageField")}
        value={pending.shown.language ?? language}
        data-waiting-note={pending.note("language")}
        onChange={(event) => void change(event.target.value)}
      >
        {languages.map((option) => (
          <option key={option.value} value={option.value} data-description={option.name}>{option.label}</option>
        ))}
        <option value="system">{t("languageSystem")}</option>
      </AppSelect>
    </div>
  );
}

/**
 * The language on the account's own page, where the services without a choice
 * of their own lead (ACCOUNT_LANGUAGE_PLACE): `asked` as one of them does,
 * the row is in sight with the keys on its choice.
 */
export function AccountLanguageSection({ session, asked }: { session: Session; asked: boolean }) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const [refused, setRefused] = useState("");
  const section = useRef<HTMLElement>(null);
  useEffect(() => { if (asked) showInScreen(section.current, "nearest"); }, [asked]);
  if (isPhoneApp()) return null;
  return (
    <section ref={section} className={styles.section} role="region" aria-label={t("languageField")} data-account-language>
      <div className={styles.sectionTitle}>{t("languageField")}</div>
      <AccountLanguageRow session={session} onRefused={setRefused} autoFocus={asked} />
      {refused ? <div className={styles.notice} role="alert" {...writeUncertainMark(refused)}>{refused}</div> : null}
    </section>
  );
}
