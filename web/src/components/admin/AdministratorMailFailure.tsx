import { useTranslation } from "react-i18next";
import type { AdministratorAuthMailFailure } from "../../administratorWire.generated";
import { authErrorCodes } from "@/authWire.generated";
import { activeDateLocale } from "@/lib/i18n";
import { joinSentences } from "@/lib/sentenceGap";
import { SettingRow } from "./AdministratorSettingRows";
import { SMTP_FAILURE_TEXT } from "./smtpFailureText";

/** A mail server that took a mail since is over its failure; one person's refused address isn't. */
export function endsWithAnotherMail(failure: AdministratorAuthMailFailure): boolean {
  return failure.code !== authErrorCodes.emailRecipientRefused;
}

/**
 * The last mail asked for at the login screen that didn't go: whoever asked
 * isn't told, so it is said here, with when, what for and what to check.
 */
export function AdministratorMailFailure({ failure }: { failure: AdministratorAuthMailFailure }) {
  const { t } = useTranslation(["serverConsole", "workspaceSettingsDialog"]);
  const at = new Date(failure.at);
  const when = Number.isNaN(at.getTime()) ? failure.at : new Intl.DateTimeFormat(activeDateLocale(), { dateStyle: "long", timeStyle: "short" }).format(at);
  const step = SMTP_FAILURE_TEXT[failure.code];
  const why = !endsWithAnotherMail(failure) ? t("serverConsole:email.unsentRecipient")
    : failure.code === authErrorCodes.emailDeliveryUncertain ? t("serverConsole:email.unsentUncertain")
      : step ? t(`workspaceSettingsDialog:${step}`) : t("serverConsole:email.unsentUnknown");
  const what = t(failure.kind === "password_reset" ? "serverConsole:email.unsentReset" : "serverConsole:email.unsentVerification", { when });
  return (
    <SettingRow title={t("serverConsole:email.unsent")} description={joinSentences([what, why])} data-administrator-mail-failure={failure.code}>
      {null}
    </SettingRow>
  );
}
