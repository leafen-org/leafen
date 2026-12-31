import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import type { PageGuestLink } from "@/accessRequestWire.generated";
import { titleWithClosedMentions } from "@/lib/closedMentions";
import { activeDateLocale, shortTimeFields } from "@/lib/i18n";
import { untitledPageDisplayTitle } from "@/lib/pageTitle";
import { listed } from "@/lib/sentenceGap";
import { sharePermissionLabel } from "./TopBarSharePermissionPicker";
import styles from "./GuestInviteLinkRow.module.css";

/**
 * One guest invite link still usable, the same in a page's share window, the
 * settings' guests and the question before a guest is taken out: its role,
 * end and who it is for or how many came in by it, over its pages, who made
 * it where asked, and why it lets no one in as things are
 * (page_guest_link_door.go). Pages its reader may not open are counted, never
 * named. "링크 끄기" is there wherever the server lets the reader turn it off:
 * their own, or any as the workspace's owner (page_guest_link_turn_off.go).
 */
export function GuestInviteLinkRow({ link, maker = false, disabled = false, onTurnOff, off }: {
  link: PageGuestLink;
  /** Says who made it, in a list of more than one person's. */
  maker?: boolean;
  disabled?: boolean;
  onTurnOff(link: PageGuestLink): void;
  /** What stands in the button's place once it is off, in a list that keeps the line. */
  off?: ReactNode;
}) {
  const { t } = useTranslation("topBar");
  const named = link.pages.map((page) => titleWithClosedMentions(page.title) || untitledPageDisplayTitle("page"));
  const closed = link.closedPages ?? 0;
  const pages = listed(closed ? [...named, closed > 1 ? `${t("noAccess")} (${closed})` : t("noAccess")] : named);
  // Stopped by who made it, it says who, for the reader to ask them: not on a link of the reader's own, nor where a setting stops it.
  const stopped = link.stopped === "makerCannotInvite" && link.createdByName && !link.mine
    ? t("guestLinkStoppedMaker", { name: link.createdByName }) : t("guestLinkStopped");
  const until = new Intl.DateTimeFormat(activeDateLocale(), { month: "short", day: "numeric", ...shortTimeFields() }).format(new Date(link.expiresAt));
  return <div className={styles.link} data-share-guest-link={link.id} data-stopped={link.stopped}>
    <span className={styles.text}>
      <span>{[sharePermissionLabel(link.role, t), t("guestLinkUntil", { date: until }),
        link.reusable ? t("guestLinkJoined", { count: link.uses ?? 0 }) : t("guestLinkOnceMark")].join(" · ")}</span>
      <span className={styles.pages}>{pages}</span>
      {maker && link.createdByName ? <span className={styles.pages} data-guest-link-maker>{t("guestLinkMaker", { name: link.createdByName })}</span> : null}
      {link.stopped ? <span className={styles.stopped} data-share-guest-link-stopped>{stopped}</span> : null}
    </span>
    {off ?? (link.revocable ? <button type="button" className={styles.off} disabled={disabled} data-share-guest-link-off
      onClick={() => onTurnOff(link)}>{t("guestLinkTurnOff")}</button> : null)}
  </div>;
}
