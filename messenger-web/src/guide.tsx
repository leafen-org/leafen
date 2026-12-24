// Where the messenger's "learn more" lines lead: the messenger's chapter of
// Leafen's own guide, at a section — never another product's help. One place,
// so a chapter that moves is followed in one line.
import type { ReactNode } from "react";

import * as I from "./icons";

const CHAPTER = "https://github.com/leafen-org/leafen/blob/main/docs/guide/messenger.md";

// The chapter's sections the screens lead to.
type Section = "guests" | "channels-with-other-organizations" | "what-people-of-another-organization-may-do" | "hiding-people" | "workflows" | "apps-and-bots"
  | "channel-templates" | "channels-in-several-workspaces" | "search" | "notifications" | "unsending-a-message" | "security-advisor";

/** The messenger's chapter at a section. */
const guideUrl = (section: Section): string => `${CHAPTER}#${section}`;

/** A line's link into the guide, opened beside the messenger; marked, it
 * stands by itself with the ⓘ before it, as at the foot of a window — or a
 * question mark, as beside a part's title (help). */
export function GuideLink(props: { to: Section; marked?: boolean; help?: boolean; children: ReactNode }) {
  return (
    <a className={props.marked ? "m-guide-link m-guide-marked" : "m-guide-link"} href={guideUrl(props.to)} target="_blank" rel="noreferrer">
      {props.marked && (props.help ? <I.Help size={16} /> : <I.Info size={16} />)}
      {props.children}
    </a>
  );
}
