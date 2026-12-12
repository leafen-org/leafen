import { useTranslation } from "react-i18next";
import { HoverTip } from "@/components/IconTipButton";
import { PhoneSheetGroup, PhoneSheetRow } from "@/components/shell/PhoneSheet";
import { QuestionCircleIcon } from "@/icons/leafen/automationIcons";
import { guideSectionUrl, type GuidePlace } from "@/lib/guideSections";
import { sentenceGap } from "@/lib/sentenceGap";
import type { ReactNode } from "react";
import styles from "./GuideHelp.module.css";

/** Every help of the screens opens its guide section in a new tab, leaving the screen as it was. */
const NEW_TAB = { target: "_blank", rel: "noopener noreferrer" } as const;

/** What a help is called, a name of the "guide" group of the common words: its place's own unless said. */
type GuideWords = GuidePlace | "teamspaceSecurity" | "help" | "learnMore" | "managedUsers" | "singleSignOn";

function useGuideWords(words: GuideWords): string {
  const { t } = useTranslation("common");
  return t(`guide.${words}`);
}

/**
 * A menu's or a picker's last row, under a line: a circled "?" and its name
 * ("데이터베이스 사용법", "리마인더에 대해 알아보기") in the foot's grey, a
 * row's height and hover. It opens the guide's section on what the menu
 * works on.
 */
export function MenuGuideRow({ place, words = place, tone = "foot" }: {
  place: GuidePlace; words?: GuideWords;
  /**
   * In a settings panel the row takes the panel's grey ("데이터 소스에 대해 알아보기"), in a menu its foot's; a
   * menu's footer ("각 역할에 대해 자세히 알아보기") stands under a line from edge to edge, 36px high with 8px all round.
   */
  tone?: "foot" | "panel" | "footer";
}) {
  const label = useGuideWords(words);
  return (
    <>
      <div className={styles.line} role="separator" data-tone={tone} />
      <a className={styles.menuRow} href={guideSectionUrl(place)} {...NEW_TAB} data-guide-row={place} data-tone={tone}>
        <QuestionCircleIcon size="regular" aria-hidden="true" />
        <span>{label}</span>
      </a>
    </>
  );
}

/**
 * A settings panel's help row, after its last action and in that action's
 * own row (`className`, its icon box `iconClassName`): the circled "?" and
 * its name in the panel's grey — "그룹화 사용법" under "그룹화 제거", "속성
 * 사용법" under "새 속성".
 */
export function PanelGuideLink({ place, words = place, className, iconClassName }: {
  place: GuidePlace; words?: GuideWords; className?: string; iconClassName?: string;
}) {
  const label = useGuideWords(words);
  const mark = <QuestionCircleIcon size="regular" aria-hidden="true" />;
  return (
    <a className={`${styles.panelLink} ${className ?? ""}`} href={guideSectionUrl(place)} {...NEW_TAB} data-guide-row={place}>
      {iconClassName ? <span className={iconClassName} aria-hidden="true">{mark}</span> : mark}
      <span>{label}</span>
    </a>
  );
}

/**
 * A touch screen's sheet's last group, under the one of who edited last: one
 * grey row, the circled "?" and its name ("데이터베이스 사용법"), opening the
 * guide's section in a new tab over the sheet.
 */
export function SheetGuideGroup({ place, words = place }: { place: GuidePlace; words?: GuideWords }) {
  const label = useGuideWords(words);
  return (
    <PhoneSheetGroup>
      <PhoneSheetRow more={false} muted icon={<QuestionCircleIcon size="regular" />} label={label} data={{ "data-guide-row": place }}
        onPress={() => { window.open(guideSectionUrl(place), "_blank", "noopener,noreferrer"); }} />
    </PhoneSheetGroup>
  );
}

/**
 * A circled "?" alone at the end of a strip or a head, named for the
 * reader's tools: a 24px box with the mark in the icons' grey, lit under the
 * pointer — 16px at the trash window's foot, 20px at a menu's head (the
 * database templates'); a section heading's (the share window's page-level
 * rules) in the fainter grey.
 */
export function GuideHelpButton({ place, words = place, mark = "small", faint = false, className }: {
  place: GuidePlace; words?: GuideWords; mark?: "small" | "regular"; faint?: boolean;
  /** A head's own icon button look in place of the box's (a phone's formula editor head). */
  className?: string;
}) {
  const label = useGuideWords(words);
  return (
    <a className={className ?? `${styles.button} ${faint ? styles.faintButton : ""}`} href={guideSectionUrl(place)} {...NEW_TAB} aria-label={label}
      data-guide-button={place}>
      <QuestionCircleIcon size={mark} aria-hidden="true" />
    </a>
  );
}

/**
 * A field name's "?", 4px after it: the same 24px box and 16px mark in the
 * icons' grey, named for the reader's tools by its place and in the dark tip
 * above it "자세히 알아보기" — the webhook action's "URL".
 */
export function GuideFieldHelp({ place, words = place }: { place: GuidePlace; words?: GuideWords }) {
  const label = useGuideWords(words), tip = useGuideWords("learnMore");
  return (
    <HoverTip label={tip} placement="top" className={styles.tipHolder}>
      <a className={styles.button} href={guideSectionUrl(place)} {...NEW_TAB} aria-label={label} data-guide-button={place}>
        <QuestionCircleIcon size="small" aria-hidden="true" />
      </a>
    </HoverTip>
  );
}

/**
 * A band's "?", 8px after the words it explains: the same 24px box with the
 * 20px mark in the band's own ink, named in the dark tip above it ("자세히
 * 알아보기") — the band over a template being edited.
 */
export function GuideTipButton({ place, words = "learnMore" }: { place: GuidePlace; words?: GuideWords }) {
  const label = useGuideWords(words);
  return (
    <HoverTip label={label} placement="top" className={styles.tipHolder}>
      <a className={`${styles.button} ${styles.inkButton}`} href={guideSectionUrl(place)} {...NEW_TAB} aria-label={label} data-guide-button={place}>
        <QuestionCircleIcon size="regular" aria-hidden="true" />
      </a>
    </HoverTip>
  );
}

/**
 * A phone sheet's head "?": the same mark, 22px in a finger's 36×44 box at
 * the head's start, opening the guide over the sheet that stays open.
 */
export function GuidePhoneHeadButton({ place, words = place }: { place: GuidePlace; words?: GuideWords }) {
  const label = useGuideWords(words);
  return (
    <a className={styles.phoneHead} href={guideSectionUrl(place)} {...NEW_TAB} aria-label={label} data-guide-button={place}>
      <QuestionCircleIcon size="wide" aria-hidden="true" />
    </a>
  );
}

/**
 * A heading's "ⓘ", 4px after its words: the 16px mark in the icons' grey,
 * its name in the dark tip beside it ("자동화에 대해 알아보기"); a line's
 * (the publish tab's "리펜으로 웹사이트를 만듭니다.") in the fainter grey, its
 * tip under it.
 */
export function GuideHeadMark({ place, words = place, line = false }: { place: GuidePlace; words?: GuideWords; line?: boolean }) {
  const label = useGuideWords(words);
  return (
    <HoverTip label={label} placement={line ? "bottom" : "right"} className={`${styles.headMark} ${line ? styles.lineMark : ""}`}>
      <a href={guideSectionUrl(place)} {...NEW_TAB} aria-label={label} data-guide-mark={place}>
        <QuestionCircleIcon size="small" aria-hidden="true" />
      </a>
    </HoverTip>
  );
}

/**
 * A window's help at its foot beside its buttons: the circled "?" and its
 * words, both in the secondary grey, a 24px row rounded 6px and
 * lit under the pointer — the new teamspace window's "팀스페이스에 대해 알아보기";
 * a window may size and colour it its own way (`className`).
 */
export function GuideTextLink({ place, words = place, className = "" }: { place: GuidePlace; words?: GuideWords; className?: string }) {
  const label = useGuideWords(words);
  return (
    <a className={`${styles.textLink} ${className}`} href={guideSectionUrl(place)} {...NEW_TAB} data-guide-link={place}>
      <QuestionCircleIcon size="small" aria-hidden="true" />
      <span>{label}</span>
    </a>
  );
}

/**
 * A plate's "자세히 알아보기", on a line of its own under the plate's words:
 * in their 14px grey over a hairline in the tertiary grey — the plate of a
 * video this device can't play, or of an embed that won't load.
 */
export function GuidePlateLink({ place, words = "learnMore" }: { place: GuidePlace; words?: GuideWords }) {
  const label = useGuideWords(words);
  return <>
    <br />
    <a className={styles.plateLink} href={guideSectionUrl(place)} {...NEW_TAB} data-guide-link={place}>{label}</a>
  </>;
}

/**
 * A settings section's line ends with the blue "자세히 알아보기", 8px after
 * its words (Settings › 사람, 애널리틱스, 가져오기, 연결, 에이전트, 팀스페이스).
 */
export function GuideSubtitleLink({ place }: { place: GuidePlace }) {
  const label = useGuideWords("learnMore");
  return <a className={styles.subtitleLink} href={guideSectionUrl(place)} {...NEW_TAB} data-guide-link={place}>{label}</a>;
}

/**
 * A description's own "자세히 알아보기" at its end, after the gap its last
 * sentence calls for (`after`): its size and grey, underlined — a settings
 * row's, a developer connection's token card's.
 */
export function GuideInlineLink({ place, words = "learnMore", after }: { place: GuidePlace; words?: GuideWords; after: string }) {
  const label = useGuideWords(words);
  return <>{sentenceGap(after)}<GuideWordsLink place={place}>{label}</GuideWordsLink></>;
}

/** Words inside a sentence that open the guide, drawn as GuideInlineLink's ("알림을 켜 둔", "버전 관리 문서"). */
export function GuideWordsLink({ place, children }: { place: GuidePlace; children?: ReactNode }) {
  return <a className={styles.inlineLink} href={guideSectionUrl(place)} {...NEW_TAB} data-guide-link={place}>{children}</a>;
}

/**
 * A settings row's help on a line of its own under it, 12px down: the
 * circled "?" and its words in the tertiary grey, the circle at the
 * settings' start edge ("? 자세히 알아보기" under the page views switch, "? 알림
 * 알아보기" at the notifications' end).
 */
export function GuideSettingsRow({ place, words = "learnMore", spacing = "under" }: {
  place: GuidePlace; words?: GuideWords;
  /**
   * Under a row, 12px down; leading a section's rows after its words ("관리 대상 사용자에 대해 알아보기"), 18px down
   * and 16px over them; first under a section's heading ("SAML SSO에 대해 알아보기"), 24px over its rows; at a
   * page's end, past its last section.
   */
  spacing?: "under" | "lead" | "first" | "end";
}) {
  return <div className={styles.settingsRow} data-spacing={spacing}><GuideTextLink place={place} words={words} /></div>;
}

/**
 * A window's "자세히 알아보기" at the start of its foot, before its buttons: a
 * 32px quiet button of 14px medium words in the secondary grey (the property
 * access window's).
 */
export function GuideFootButton({ place, words = "learnMore" }: { place: GuidePlace; words?: GuideWords }) {
  const label = useGuideWords(words);
  return <a className={styles.footButton} href={guideSectionUrl(place)} {...NEW_TAB} data-guide-link={place}>{label}</a>;
}

/**
 * A side panel's foot under what scrolls: a line, 12px and 16px in, the
 * circled "?" and "자세히 알아보기" in the panel's grey (the page's analytics).
 */
export function GuidePanelFoot({ place, words = "learnMore" }: { place: GuidePlace; words?: GuideWords }) {
  return <div className={styles.panelFoot}><GuideTextLink place={place} words={words} className={styles.panelFootLink} /></div>;
}

/**
 * A setting's name's "?", 2px after it: the 16px mark in the tertiary grey,
 * named for the reader's tools only (the members' export).
 */
export function GuideNameMark({ place, words = "learnMore" }: { place: GuidePlace; words?: GuideWords }) {
  const label = useGuideWords(words);
  return (
    <a className={styles.nameMark} href={guideSectionUrl(place)} {...NEW_TAB} aria-label={label} data-guide-mark={place}>
      <QuestionCircleIcon size="small" aria-hidden="true" />
    </a>
  );
}
