import { useRef, useState, type ReactNode, type RefObject } from "react";
import { sentencePlaces } from "../../../../shared-web/src/sentencePlaces";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { formSubmitterAccesses, type FormSubmitterAccess } from "@/formWire.generated";
import { SwitchMark } from "@/components/Switch";
import { AnonymousPersonIcon, CheckIcon, ChevronDown, ChevronRight, CodeIcon, LinkIcon, LockedDocumentIcon, PersonCircleIcon } from "@/icons/leafen";
import { NativeMenuItem, useNativeMenu } from "@/lib/nativeMenu";
import { placeAround, popoverPlacementStyle, popoverRectOf, type PopoverRect, usePopoverPlacement } from "@/lib/popoverPlacement";
import type { FormAudience } from "@/lib/types";
import { loadSession } from "@/lib/authSessionStore";
import { LocalAddressHint } from "@/components/product/LocalAddressHint";
import { EmbedCodeScreen } from "@/components/page/TopBarSitePublished";
import { formEmbedCode } from "@/lib/socialShare";
import { phoneScreen } from "@/lib/screenKind";
import { useFormPublishingOff } from "./useFormPublishingOff";
import { FormSharePhoneSheet } from "./FormSharePhoneSheet";
import styles from "./FormView.module.css";
import own from "./FormShareMenu.module.css";
import { ownWords } from "@/lib/textDirection";
import { TurnedOffNote } from "@/components/page/TurnedOffNote";

// What a signed-in respondent may do on the page their response creates, as
// the share menu names each level.
export const submitterAccessLabels: Record<FormSubmitterAccess, string> = {
  [formSubmitterAccesses.none]: "formView:submitterAccessNone",
  [formSubmitterAccesses.reader]: "formView:submitterAccessReader",
  [formSubmitterAccesses.commentOnly]: "formView:submitterAccessCommentOnly",
  [formSubmitterAccesses.readAndWrite]: "formView:submitterAccessReadAndWrite",
  [formSubmitterAccesses.editor]: "formView:submitterAccessEditor",
};

const AUDIENCES: FormAudience[] = ["workspace", "web", "none"];

export type Choice<T extends string> = { value: T; label: string; /** The label as drawn, where it isn't the plain words. */ shown?: ReactNode; tag?: { text: string; tone: "public" | "private" }; disabled?: boolean };

export type FormShareMenuProps = {
  anchor: RefObject<HTMLElement | null>;
  /** The form's page, whose share window says whether it may go on the web. */
  pageId: string;
  audience: FormAudience;
  anonymous: boolean;
  onAnonymous: (anonymous: boolean) => void;
  submitterAccess: FormSubmitterAccess;
  /** A form asking for people or related pages answers only the workspace's members. */
  webDisabled: boolean;
  canCopy: boolean;
  saving: boolean;
  /** The form's link, once it has one. */
  link: string;
  workspaceName: string;
  error: string;
  onAudience: (audience: FormAudience) => void;
  onSubmitterAccess: (access: FormSubmitterAccess) => void;
  onCopy: () => void;
  onClose: () => void;
};

/**
 * "양식 공유", as the builder's bar and its "변경" open it: on a phone a
 * bottom sheet (FormSharePhoneSheet), elsewhere — a tablet's touch screen too —
 * the window under the button (FormSharePopover).
 */
export function FormShareMenu(props: FormShareMenuProps) {
  const choices = useFormShareChoices(props);
  return phoneScreen() ? <FormSharePhoneSheet {...props} choices={choices} /> : <FormSharePopover {...props} choices={choices} />;
}

export type FormShareChoices = ReturnType<typeof useFormShareChoices>;

/** Who may fill the form and what its respondents may do, as both shapes of "양식 공유" name and offer them. */
function useFormShareChoices({ pageId, workspaceName, webDisabled }: Pick<FormShareMenuProps, "pageId" | "workspaceName" | "webDisabled">) {
  const { t } = useTranslation("formView");
  // The account signed in here, whose being the server's administrator offers outside access.
  const [session] = useState(loadSession);
  const publishingOff = useFormPublishingOff(session, pageId), publishing = !publishingOff;
  const audienceLabel = (value: FormAudience) => value === "workspace"
    ? workspaceName ? t("audienceWorkspaceNamed", { workspace: workspaceName }) : t("audienceWorkspace")
    : t(value === "web" ? "audienceWeb" : "audienceNone");
  // Shown, a long workspace's name is cut short alone: the words around it say who may.
  const audienceShown = (value: FormAudience) => value === "workspace" && workspaceName
    ? <span className={own.shareNamed}>{sentencePlaces({ workspace: <span className={own.shareName} {...ownWords()}>{workspaceName}</span> },
      (at) => t("audienceWorkspaceNamed", at), (words) => <span className={own.shareWords}>{words}</span>)}</span>
    : audienceLabel(value);
  const audiences: Choice<FormAudience>[] = AUDIENCES.map((value) => ({
    value, label: audienceLabel(value), shown: audienceShown(value), disabled: value === "web" && (webDisabled || !publishing),
    tag: value === "web" ? { text: t("audienceWebTag"), tone: "public" } : value === "none" ? { text: t("audienceNoneTag"), tone: "private" } : undefined,
  }));
  const accesses: Choice<FormSubmitterAccess>[] = Object.values(formSubmitterAccesses)
    .map((value) => ({ value, label: t(submitterAccessLabels[value].replace("formView:", "")) }));
  // The audience row names a web form "공개" and a closed one "비공개" beside its choice, as its list does.
  const audienceTag = (value: FormAudience) => {
    const tag = audiences.find((choice) => choice.value === value)?.tag;
    return tag ? <span className={own.shareTag} data-tone={tag.tone} data-form-share-tag>{tag.text}</span> : null;
  };
  return { session, publishing, publishingOff, audienceShown, audienceTag, audiences, accesses };
}

/**
 * "양식 공유" as a window: 480 wide under the button, "작성 가능한 사용자 ›"
 * and "제출물 사용 권한 ›" rows naming their choice in grey, each opening its list
 * under it, then the form's link beside "폼 링크 복사하기". A form open to anyone
 * with its link has "이 양식 임베드 ›" under its answers' switch instead, which
 * turns the window to the code that frames it in another site, "‹" back.
 */
function FormSharePopover({
  anchor, audience, anonymous, submitterAccess, webDisabled, canCopy, saving, link, error,
  onAudience, onAnonymous, onSubmitterAccess, onCopy, onClose, choices,
}: FormShareMenuProps & { choices: FormShareChoices }) {
  const { t } = useTranslation("formView");
  const { session, publishing, publishingOff, audienceShown, audienceTag, audiences, accesses } = choices;
  const menu = useRef<HTMLDivElement>(null);
  const [open, setOpen] = useState<{ list: "audience" | "access"; anchor: PopoverRect } | null>(null);
  const [embedding, setEmbedding] = useState(false);
  const place = usePopoverPlacement(menu, (size, viewport) => placeAround(
    popoverRectOf(anchor.current) ?? { top: 0, bottom: 0, left: 0, right: 0 }, size, viewport, { gap: 8 }),
  [anchor], undefined, { kind: "menu", onEscape: onClose, onOutsidePress: onClose, inside: () => [anchor.current] });
  // A held row reads as the others but opens nothing while answers are anonymous.
  const row = (list: "audience" | "access", icon: React.ReactNode, label: string, value: ReactNode, disabled = false, held = false, tag: React.ReactNode = null) => (
    <button type="button" className={own.shareRow} aria-haspopup="menu" aria-expanded={open?.list === list} disabled={disabled}
      aria-disabled={held || undefined} data-form-share-row={list}
      onClick={(event) => { if (!held) setOpen(open?.list === list ? null : { list, anchor: popoverRectOf(event.currentTarget)! }); }}>
      {icon}<span>{label}</span><span className={own.shareRowValue}>{value}</span>{tag}
      {open?.list === list ? <ChevronDown size="small" aria-hidden="true" /> : <ChevronRight size="small" aria-hidden="true" />}
    </button>
  );
  // A form closed or kept to its workspace again goes back from the code to the window.
  if (embedding && audience === "web") {
    return (
      <div ref={menu} className={`${styles.shareMenu} ${own.embed}`} role="dialog" aria-label={t("embedForm")} style={popoverPlacementStyle(place)}
        data-form-share-menu>
        <EmbedCodeScreen title={t("embedForm")} panel="form-embed" code={formEmbedCode(link)} ready={canCopy && Boolean(link)}
          onBack={() => setEmbedding(false)} />
      </div>
    );
  }
  return (
    <div ref={menu} className={styles.shareMenu} role="dialog" aria-label={t("shareForm")} style={popoverPlacementStyle(place)}
      data-form-share-menu>
      {row("audience", <PersonCircleIcon size="regular" aria-hidden="true" />, t("whoCanFill"), audienceShown(audience), false, false, audienceTag(audience))}
      {/* A closed form shows who can fill it and its link alone. */}
      {audience === "none" ? null : <>
      {/* A web form's answers come from no one known: its switch stands on and greyed, and its respondents
          get no page, so "제출물 사용 권한" goes. */}
      <button type="button" role="switch" aria-checked={anonymous || audience === "web"} className={own.shareRow} data-form-share-row="anonymous"
        disabled={audience === "web"} onClick={() => onAnonymous(!anonymous)}>
        <AnonymousPersonIcon size="regular" aria-hidden="true" /><span>{t("anonymousResponses")}</span><span className={own.shareRowValue} /><SwitchMark on={anonymous || audience === "web"} />
      </button>
      {/* Another site may frame a form open to anyone with its link, while publishing is on. */}
      {audience === "web" ? (
        <button type="button" className={own.shareRow} disabled={!publishing} data-form-share-row="embed" onClick={() => setEmbedding(true)}>
          <CodeIcon size="regular" aria-hidden="true" /><span>{t("embedForm")}</span><span className={own.shareRowValue} />
          <ChevronRight size="small" aria-hidden="true" />
        </button>
      ) : null}
      {/* An anonymous form's read "사용 권한 없음" while it is on and keep their choice for when it is off. */}
      {audience === "web" ? null : row("access", <LockedDocumentIcon size="regular" aria-hidden="true" />, t("submitterAccess"),
        t(submitterAccessLabels[anonymous ? formSubmitterAccesses.none : submitterAccess].replace("formView:", "")), false, anonymous)}
      </>}
      <div className={own.shareLink}>
        <span className={own.shareAddress}><input readOnly value={link} aria-label={t("formLink")} onFocus={(event) => event.currentTarget.select()} data-form-link /></span>
        <button type="button" disabled={!canCopy || saving || audience === "none"} onClick={onCopy} data-form-copy-link>
          <LinkIcon size="regular" aria-hidden="true" />{t("copyLink")}
        </button>
      </div>
      {webDisabled && audience === "web" ? <p className={styles.error} role="alert">{t("referenceAudienceRequired")}</p> : null}
      {/* Its organization or teamspace keeps publishing off: said as the page's share window says it. */}
      {publishingOff ? <TurnedOffNote what="publishing" off={publishingOff} shut={audience === "web" ? t("topBar:webShutForm") : ""} onOpen={onClose}
        className={own.publishingOff} data-form-publishing-off="" /> : null}
      {/* Open to anyone with its link on a server no one outside opens: said here, where it is chosen (LocalAddressHint `purpose`). */}
      {audience === "web" ? <LocalAddressHint session={session} address={link || undefined} purpose="form" /> : null}
      {error ? <p className={styles.error} role="alert">{error}</p> : null}
      {open?.list === "audience" ? (
        <ShareChoices anchor={open.anchor} label={t("whoCanFill")} choices={audiences} current={audience}
          onChoose={(value) => { setOpen(null); onAudience(value); }} onClose={() => setOpen(null)} />
      ) : open?.list === "access" ? (
        <ShareChoices anchor={open.anchor} label={t("submitterAccess")} choices={accesses} current={submitterAccess}
          onChoose={(value) => { setOpen(null); onSubmitterAccess(value); }} onClose={() => setOpen(null)} />
      ) : null}
    </div>
  );
}

/** A row's list, 300 wide under it at its right end; the current one checked. */
function ShareChoices<T extends string>({ anchor, label, choices, current, onChoose, onClose }: {
  anchor: PopoverRect; label: string; choices: Choice<T>[]; current: T; onChoose(value: T): void; onClose(): void;
}) {
  const list = useRef<HTMLDivElement>(null);
  const place = usePopoverPlacement(list, (size, viewport) => placeAround(anchor, size, viewport, { gap: 0, align: "end" }),
    [anchor.left, anchor.bottom], undefined, { kind: "menu", restoreFocus: false, onEscape: onClose, onOutsidePress: onClose });
  const picker = useNativeMenu({ items: choices, open: true, menuRef: list, label, keyOf: (choice) => choice.value,
    textOf: (choice) => choice.label, firstKey: current, disabledKeys: choices.filter((choice) => choice.disabled).map((choice) => choice.value),
    onAction: (choice) => onChoose(choice.value) });
  return createPortal(
    <div {...picker.menuProps} ref={list} className={own.shareChoices} style={popoverPlacementStyle(place)}>
      {choices.map((choice) => (
        <NativeMenuItem key={choice.value} state={picker.state} itemKey={choice.value} data-form-share-choice={choice.value}>
          {({ labelProps }) => <>
            <span {...labelProps}>{choice.shown ?? choice.label}</span>
            {choice.tag ? <span className={own.shareTag} data-tone={choice.tag.tone}>{choice.tag.text}</span> : null}
            {choice.value === current ? <CheckIcon size="small" className={own.shareCheck} aria-hidden="true" /> : null}
          </>}
        </NativeMenuItem>
      ))}
    </div>,
    document.body,
  );
}
