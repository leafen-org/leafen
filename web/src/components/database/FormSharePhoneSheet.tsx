import { useState } from "react";
import { useTranslation } from "react-i18next";
import { formSubmitterAccesses } from "@/formWire.generated";
import { AnonymousPersonIcon, LinkIcon, LockedDocumentIcon, PersonCircleIcon } from "@/icons/leafen";
import { LocalAddressHint } from "@/components/product/LocalAddressHint";
import { PhoneSheet, PhoneSheetGroup, PhoneSheetMenu, PhoneSheetRow, PhoneSheetSwitch } from "../shell/PhoneSheet";
import { PhoneSheetTick } from "./TablePropertyPhoneSheet";
import type { Choice, FormShareChoices, FormShareMenuProps } from "./FormShareMenu";
import styles from "./FormView.module.css";
import menuStyles from "./FormShareMenu.module.css";
import own from "./FormSharePhoneSheet.module.css";

/**
 * "양식 공유" on a phone, as Notion's (seen 2026-12-05 on a Galaxy A90 at 411,
 * in Chrome's page as the form's owner and in Notion's app): a sheet from the
 * screen's middle under its title, "작성 가능한 사용자 ›", "익명의 응답" with
 * its switch and "제출물 사용 권한 ›" in one group, each naming its choice in
 * grey, the form's link beside "폼 링크 복사하기" under them; a row's list is a
 * short list at the screen's bottom over it, the current one ticked and the
 * web one tagged (PhoneSheetMenu). A phone edits no form, but shares it:
 * before, the window this stands for was drawn inside the builder a touch
 * screen hides, and "공유" opened nothing to see.
 */
export function FormSharePhoneSheet({
  audience, anonymous, submitterAccess, webDisabled, canCopy, saving, link, status, error,
  onAudience, onAnonymous, onSubmitterAccess, onCopy, onClose, choices,
}: FormShareMenuProps & { choices: FormShareChoices }) {
  const { t } = useTranslation("formView");
  const { session, publishing, audienceLabel, audiences, accesses } = choices;
  const [open, setOpen] = useState<"audience" | "access" | null>(null);
  const shownAccess = anonymous ? formSubmitterAccesses.none : submitterAccess;
  // A row's list: picking one closes it.
  const list = <T extends string>(label: string, choices: Choice<T>[], current: T, onPick: (value: T) => void) => (
    <PhoneSheetMenu label={label} onClose={() => setOpen(null)}>
      {choices.map((choice) => (
        <PhoneSheetRow key={choice.value} more={false} disabled={choice.disabled}
          label={<>{choice.label}{choice.tag ? <span className={`${styles.shareTag} ${own.tag}`} data-tone={choice.tag.tone}>{choice.tag.text}</span> : null}</>}
          value={choice.value === current ? <PhoneSheetTick /> : undefined}
          onPress={() => { setOpen(null); onPick(choice.value); }}
          data={{ "data-form-share-choice": choice.value, "data-chosen": choice.value === current ? "true" : undefined }} />
      ))}
    </PhoneSheetMenu>
  );
  return (
    <>
      <PhoneSheet title={t("shareForm")} size="half" onClose={onClose} data={{ "data-form-share-menu": "", "data-form-share-sheet": "" }}>
        <PhoneSheetGroup>
          <PhoneSheetRow icon={<PersonCircleIcon size="regular" />} label={t("whoCanFill")}
            value={<span className={own.value}>{audienceLabel(audience)}</span>}
            onPress={() => setOpen("audience")} data={{ "data-form-share-row": "audience" }} />
          {/* A closed form shows who can fill it and its link alone (Notion's, seen 2026-11-05). */}
          {audience === "none" ? null : <>
            <PhoneSheetRow icon={<AnonymousPersonIcon size="regular" />} label={t("anonymousResponses")} more={false}
              value={<PhoneSheetSwitch on={anonymous} />} onPress={() => onAnonymous(!anonymous)}
              data={{ "data-form-share-row": "anonymous", "data-on": anonymous ? "true" : undefined }} />
            {/* A web form's respondents are unknown, so its pages are shared with no one; an anonymous form's
                reads "사용 권한 없음" while it is on (FormSharePopover's rows). */}
            <PhoneSheetRow icon={<LockedDocumentIcon size="regular" />} label={t("submitterAccess")}
              value={<span className={own.value}>{accesses.find((choice) => choice.value === shownAccess)?.label}</span>}
              disabled={audience === "web"} onPress={() => { if (!anonymous) setOpen("access"); }}
              data={{ "data-form-share-row": "access" }} />
          </>}
        </PhoneSheetGroup>
        <div className={`${styles.shareLink} ${own.link}`}>
          <input readOnly value={link} aria-label={t("formLink")} onFocus={(event) => event.currentTarget.select()} data-form-link />
          <button type="button" disabled={!canCopy || saving || audience === "none"} onClick={onCopy} data-form-copy-link>
            <LinkIcon size="regular" aria-hidden="true" />{t("copyLink")}
          </button>
        </div>
        {webDisabled && audience === "web" ? <p className={styles.error} role="alert">{t("referenceAudienceRequired")}</p> : null}
        {publishing ? null : <p className={menuStyles.publishingOff} data-form-publishing-off>{t("topBar:publishingTurnedOff")}</p>}
        {audience === "web" ? <LocalAddressHint session={session} address={link || undefined} purpose="form" /> : null}
        {status ? <p className={styles.success} role="status">{status}</p> : null}
        {error ? <p className={styles.error} role="alert">{error}</p> : null}
      </PhoneSheet>
      {open === "audience" ? list(t("whoCanFill"), audiences, audience, onAudience)
        : open === "access" ? list(t("submitterAccess"), accesses, submitterAccess, onSubmitterAccess) : null}
    </>
  );
}
