import { useState } from "react";
import { useTranslation } from "react-i18next";
import { formSubmitterAccesses } from "@/formWire.generated";
import { AnonymousPersonIcon, CodeIcon, LinkIcon, LockedDocumentIcon, PersonCircleIcon } from "@/icons/leafen";
import { LocalAddressHint } from "@/components/product/LocalAddressHint";
import { EmbedCodeScreen } from "@/components/page/TopBarSitePublished";
import { formEmbedCode } from "@/lib/socialShare";
import { PhoneSheet, PhoneSheetGroup, PhoneSheetMenu, PhoneSheetRow, PhoneSheetSwitch } from "../shell/PhoneSheet";
import { PhoneSheetTick } from "./TablePropertyPhoneSheet";
import type { Choice, FormShareChoices, FormShareMenuProps } from "./FormShareMenu";
import styles from "./FormView.module.css";
import menuStyles from "./FormShareMenu.module.css";
import { TurnedOffNote } from "@/components/page/TurnedOffNote";
import own from "./FormSharePhoneSheet.module.css";

/**
 * "양식 공유" on a phone: a sheet from the screen's middle under its title, "작성
 * 가능한 사용자 ›", "익명의 응답" with its switch and "제출물 사용 권한 ›" in one group, each
 * naming its choice in grey, the form's link beside "폼 링크 복사하기" under them; a
 * row's list is a short list at the screen's bottom over it, the current one
 * ticked and the web one tagged (PhoneSheetMenu). A form open to anyone with its
 * link has "이 양식 임베드 ›" there instead of "제출물 사용 권한 ›", which turns the
 * sheet to the code that frames it in another site. A phone edits no form, but
 * shares it: before, the window this stands for was drawn inside the builder
 * a touch screen hides, and "공유" opened nothing to see.
 */
export function FormSharePhoneSheet({
  audience, anonymous, submitterAccess, webDisabled, canCopy, saving, link, error,
  onAudience, onAnonymous, onSubmitterAccess, onCopy, onClose, choices,
}: FormShareMenuProps & { choices: FormShareChoices }) {
  const { t } = useTranslation("formView");
  const { session, publishing, publishingOff, audienceShown, audienceTag, audiences, accesses } = choices;
  const [open, setOpen] = useState<"audience" | "access" | null>(null);
  const [embedding, setEmbedding] = useState(false);
  const shownAccess = anonymous ? formSubmitterAccesses.none : submitterAccess;
  // A row's list: picking one closes it.
  const list = <T extends string>(label: string, choices: Choice<T>[], current: T, onPick: (value: T) => void) => (
    <PhoneSheetMenu label={label} onClose={() => setOpen(null)}>
      {choices.map((choice) => (
        <PhoneSheetRow key={choice.value} more={false} disabled={choice.disabled}
          label={<>{choice.shown ?? choice.label}{choice.tag ? <span className={`${menuStyles.shareTag} ${own.tag}`} data-tone={choice.tag.tone}>{choice.tag.text}</span> : null}</>}
          value={choice.value === current ? <PhoneSheetTick /> : undefined}
          onPress={() => { setOpen(null); onPick(choice.value); }}
          data={{ "data-form-share-choice": choice.value, "data-chosen": choice.value === current ? "true" : undefined }} />
      ))}
    </PhoneSheetMenu>
  );
  if (embedding && audience === "web") {
    return (
      <PhoneSheet title={t("embedForm")} size="half" onClose={onClose}
        data={{ "data-form-share-menu": "", "data-form-share-sheet": "", "data-share-phone-sheet": "" }}>
        <EmbedCodeScreen title={t("embedForm")} panel="form-embed" code={formEmbedCode(link)} ready={canCopy && Boolean(link)}
          onBack={() => setEmbedding(false)} />
      </PhoneSheet>
    );
  }
  return (
    <>
      <PhoneSheet title={t("shareForm")} size="half" onClose={onClose} data={{ "data-form-share-menu": "", "data-form-share-sheet": "" }}>
        <PhoneSheetGroup>
          <PhoneSheetRow icon={<PersonCircleIcon size="regular" />} label={t("whoCanFill")}
            value={<><span className={own.value}>{audienceShown(audience)}</span>{audienceTag(audience)}</>}
            onPress={() => setOpen("audience")} data={{ "data-form-share-row": "audience" }} />
          {/* A closed form shows who can fill it and its link alone. */}
          {audience === "none" ? null : <>
            {/* A web form's switch stands on and greyed, its "제출물 사용 권한" gone; an anonymous form's
                reads "사용 권한 없음" while it is on (FormSharePopover's rows). */}
            <PhoneSheetRow icon={<AnonymousPersonIcon size="regular" />} label={t("anonymousResponses")} more={false}
              value={<PhoneSheetSwitch on={anonymous || audience === "web"} />} disabled={audience === "web"} onPress={() => onAnonymous(!anonymous)}
              data={{ "data-form-share-row": "anonymous", "data-on": anonymous || audience === "web" ? "true" : undefined }} />
            {audience === "web" ? <PhoneSheetRow icon={<CodeIcon size="regular" />} label={t("embedForm")} disabled={!publishing}
              onPress={() => setEmbedding(true)} data={{ "data-form-share-row": "embed" }} /> : null}
            {audience === "web" ? null : <PhoneSheetRow icon={<LockedDocumentIcon size="regular" />} label={t("submitterAccess")}
              value={<span className={own.value}>{accesses.find((choice) => choice.value === shownAccess)?.label}</span>}
              onPress={() => { if (!anonymous) setOpen("access"); }} data={{ "data-form-share-row": "access" }} />}
          </>}
        </PhoneSheetGroup>
        <div className={`${menuStyles.shareLink} ${own.link}`}>
          <span className={menuStyles.shareAddress}><input readOnly value={link} aria-label={t("formLink")} onFocus={(event) => event.currentTarget.select()} data-form-link /></span>
          <button type="button" disabled={!canCopy || saving || audience === "none"} onClick={onCopy} data-form-copy-link>
            <LinkIcon size="regular" aria-hidden="true" />{t("copyLink")}
          </button>
        </div>
        {webDisabled && audience === "web" ? <p className={styles.error} role="alert">{t("referenceAudienceRequired")}</p> : null}
        {publishingOff ? <TurnedOffNote what="publishing" off={publishingOff} shut={audience === "web" ? t("topBar:webShutForm") : ""} onOpen={onClose}
          className={menuStyles.publishingOff} data-form-publishing-off="" /> : null}
        {audience === "web" ? <LocalAddressHint session={session} address={link || undefined} purpose="form" /> : null}
        {error ? <p className={styles.error} role="alert">{error}</p> : null}
      </PhoneSheet>
      {open === "audience" ? list(t("whoCanFill"), audiences, audience, onAudience)
        : open === "access" ? list(t("submitterAccess"), accesses, submitterAccess, onSubmitterAccess) : null}
    </>
  );
}
