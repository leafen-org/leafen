import { useEffect, useRef, useState, type ComponentProps } from "react";
import type { useTranslation } from "react-i18next";
import { newId } from "@/lib/ids";
import type { ProductStatusSink } from "@/lib/productStatus";
import { publicMutationService } from "@/lib/publicMutationService";
import { serverUrl } from "@/lib/serverOrigin";
import { userErrorText } from "@/lib/settingsErrors";
import { isUncertainWrite } from "@/lib/uncertainWrites";
import type { PublicMutationInput, PublicMutationSiteAbove, PublicMutationState } from "@/publicMutationWire.generated";
import { shareErrorText, shareFieldErrors, type ShareChangeKind } from "./ShareErrorLine";
import { TopBarSharePublishTab, useShareSiteDraft } from "./TopBarSharePublishTab";
import { PUBLIC_CONTENT_CHANGED_EVENT } from "./pageShareEvents";
import type { ShareMutationOutcome, SharePage } from "./topBarShareModel";

type PublishTabProps = Omit<ComponentProps<typeof TopBarSharePublishTab>, "above">;

/**
 * The share window's "게시" tab: the page's own site, or, for a page under a
 * published one, the site it is on with it (TopBarSiteFromAbove).
 */
export function TopBarSharePublish({ onStatus, onLeaveSite, ...tab }: PublishTabProps & {
  onStatus: ProductStatusSink;
  /** Takes the page out of the site of the page above, once asked: it unlinks its sharing from that page's. */
  onLeaveSite(): void;
}) {
  const above = tab.state?.site?.published ? null : tab.state?.siteAbove;
  return above ? <TopBarSiteFromAbove {...tab} above={above} sitePath={tab.state?.sitePath ?? ""} onStatus={onStatus} onLeaveSite={onLeaveSite} />
    : <TopBarSharePublishTab {...tab} />;
}

/**
 * The tab of a page on the web by the site of a page above it: as the
 * published page's own, at this page's address there. "게시 중단" takes this
 * page alone out of the site, once asked as any change that unlinks a page's
 * sharing is. What is the whole site's — its style, its search indexing and
 * its duplicating — is read and changed on the page above, for whoever may
 * share that page, and left out for anyone else.
 */
function TopBarSiteFromAbove({ above, sitePath, page, pages, untitled, session, t, onStatus, onLeaveSite, busy, controlsDisabled, errorCode, ...tab }: PublishTabProps & {
  above: PublicMutationSiteAbove; sitePath: string; onStatus: ProductStatusSink; onLeaveSite(): void;
}) {
  const root: SharePage = pages.find((candidate) => candidate.id === above.pageId)
    ?? { id: above.pageId, workspaceId: page.workspaceId, title: above.pageTitle };
  const site = useShareSiteDraft(root, untitled, onStatus, t);
  const { state, changing, error, setError, runMutation } = useSiteAboveState({ above, session, site, onStatus, t });
  return <TopBarSharePublishTab {...tab} page={root} pages={pages} untitled={untitled} session={session} t={t} site={site}
    state={state} busy={busy || changing} controlsDisabled={controlsDisabled || changing}
    // Why the page couldn't be taken out, or why the site couldn't be changed.
    errorCode={error || errorCode} setErrorCode={(next) => { setError(next); tab.setErrorCode(next); }} runMutation={runMutation}
    above={{ page, title: above.pageTitle, database: above.database === true, link: sitePath ? serverUrl(sitePath) : "", changes: above.canManage && state?.canManage === true, onLeave: onLeaveSite }} />;
}

/** The sharing of the published page above, for whoever may change it, and a change of its site sent with it. */
function useSiteAboveState({ above, session, site, onStatus, t }: {
  above: PublicMutationSiteAbove; session: PublishTabProps["session"]; site: ReturnType<typeof useShareSiteDraft>;
  onStatus: ProductStatusSink; t: ReturnType<typeof useTranslation>["t"];
}) {
  const [state, setStateValue] = useState<PublicMutationState | null>(null);
  const [changing, setChanging] = useState(false), [error, setError] = useState("");
  const held = useRef({ state, hear: site.hear });
  held.current.hear = site.hear;
  const hear = (next: PublicMutationState) => {
    held.current.state = next;
    setStateValue(next);
    held.current.hear(next);
  };
  const manages = above.canManage;
  useEffect(() => {
    if (!manages) return undefined;
    const known = publicMutationService.lastKnown(session, above.pageId), controller = new AbortController();
    if (known) hear(known);
    publicMutationService.summary(session, above.pageId, controller.signal).then(({ state: next }) => {
      if (!controller.signal.aborted) hear(next);
    }, (failure: unknown) => {
      if (!controller.signal.aborted && !known) setError(userErrorText(failure, t("topBar:shareLoadFailed")));
    });
    return () => controller.abort();
  }, [above.pageId, manages, session, t]);

  async function runMutation(
    input: Omit<PublicMutationInput, "requestId" | "expectedRevision">, successMessage?: string, change: Pick<ShareChangeKind, "address"> = {},
  ): Promise<ShareMutationOutcome> {
    const current = held.current.state;
    if (!current || changing) return "failed";
    const { signal } = new AbortController();
    setChanging(true);
    setError("");
    site.setFieldErrors({});
    try {
      const result = await publicMutationService.mutate(session, above.pageId, { ...input, requestId: newId(), expectedRevision: current.revision }, signal);
      hear(result.state);
      window.dispatchEvent(new Event(PUBLIC_CONTENT_CHANGED_EVENT));
      if (successMessage) onStatus(successMessage, "default");
      return "succeeded";
    } catch (failure: unknown) {
      setError(shareErrorText(failure, t, { ...change, action: input.action }));
      site.setFieldErrors(shareFieldErrors(failure, t));
      if (isUncertainWrite(failure)) return "failed";
      return await publicMutationService.summary(session, above.pageId, signal)
        .then(({ state: next }): ShareMutationOutcome => { hear(next); return "recovered"; }, () => "failed" as const);
    } finally {
      setChanging(false);
    }
  }
  return { state, changing, error, setError, runMutation };
}
