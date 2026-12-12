import { ExclamationCircleFillIcon } from "@/icons/leafen";
import { blockItemText } from "./blockItemLabels";
import { GuidePlateLink } from "@/components/GuideHelp";
import styles from "./EmbedLoadFailedCard.module.css";

/**
 * Whether an embed's address is one its frame never loads, so the block
 * shows EmbedLoadFailedCard instead (embeds the block API made, or its link
 * window): an address
 * that names a scheme other than https — "http://example.com/" as much as
 * "http://abc", "http://localhost/" or "http://a example.dev", "ftp://",
 * and "example.com:8080", whose "example.com:" reads as a scheme; "ws:" and
 * "javascript:" too. One with no scheme opens over https and is
 * framed whatever its host ("abc", "not a url"), as is every https one,
 * reachable or not; "mailto:" and "tel:" are framed as they are. A
 * provider's link is judged by the player it opens (an http
 * YouTube link plays).
 */
export function embedAddressRefused(address: string) {
  const scheme = /^([a-z][a-z\d+.-]*):/iu.exec(address.trim())?.[1]?.toLowerCase();
  return Boolean(scheme) && scheme !== "https" && scheme !== "mailto" && scheme !== "tel";
}

/**
 * A card in an embed's frame that will not load: the frame's whole box on
 * the embed's placeholder ground, in its middle a grey filled "!" (48px) and
 * 14px under it a line that the embed couldn't load, in 14/20 grey, and
 * under it "자세히 알아보기" to the guide's section on embeds.
 */
export function EmbedLoadFailedCard() {
  return <div className={styles.card} role="status" data-embed-load-failed>
    <ExclamationCircleFillIcon size="empty" className={styles.mark} aria-hidden="true" />
    <div className={styles.words}>{blockItemText("embed.loadFailed")}<GuidePlateLink place="embeds" /></div>
  </div>;
}
