import { DateMentionTip } from "@/components/editor/DateMentionTip";
import { ButtonLinkPreview } from "@/components/editor/ButtonLinkPreview";
import { LinkMentionIconStyles } from "@/components/editor/LinkMentionIconStyles";
import { LinkMentionPreview } from "@/components/editor/LinkMentionPreview";
import { PageMentionPreview } from "@/components/editor/PageMentionPreview";
import type { Page, Session } from "@/types";

/**
 * The cards drawn over the product's pages: a page mention's card, an
 * outside page's mention's card, a link button's card and a date
 * mention's day in full.
 */
export function ProductPageCards({ pages, session, workspaceId }: { pages: Page[]; session: Session; workspaceId: string }) {
  return <>
    <PageMentionPreview pages={pages} session={session} workspaceId={workspaceId} />
    <LinkMentionIconStyles />
    <LinkMentionPreview />
    <ButtonLinkPreview session={session} />
    <DateMentionTip />
  </>;
}
