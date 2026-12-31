import { Suspense, useEffect, useRef, useState, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { workspaceMembershipBounds } from "@/workspaceMembershipWire.generated";
import { Copy, DotsHorizontal, Download, HamburgerIcon, Search, ShareSiteIcon, SignInIcon } from "@/icons/leafen";
import { loadSession } from "@/lib/authSessionStore";
import { lazyScreen } from "@/lib/lazyScreen";
import { duplicatePublicPage } from "@/lib/publicPageDuplicate";
import { TitleWithCustomEmoji, type NamedTitle } from "./page/TitleWithCustomEmoji";
import { PublicSiteSharePanel, type PicturedSitePage } from "./PublicSiteSharePanel";
import styles from "./PublicSiteActions.module.css";
import { errorField } from "@/lib/errorField";
import { Backdrop } from "@/lib/overlayBackdrop";
import { pagesPagePath } from "@/lib/pagesAddressSpace.mjs";

const TakeGuideWindow = lazyScreen(() => import("./take/TakeGuideWindow").then((module) => ({ default: module.TakeGuideWindow })));

type OpenMenu = "share" | "more" | "duplicate" | "sheet" | "sheet-more" | "take" | "take-elsewhere" | null;

/**
 * A published site's own buttons at the right of its top bar: "소셜 미디어에
 * 사이트 공유" and "추가 작업" (⋯). The share menu copies the page's address
 * or hands it to a service; "⋯" leads to this server's sign-in. There is no
 * "페이지 신고", "쿠키 설정" or "지금 시작하기": a site served here has no
 * hosting service behind it to report to or sign up with.
 * Where the site lets visitors duplicate it, "복제" copies the page into a
 * workspace the visitor picks, after they sign in to this server. A form's
 * page signs in where it stands (onSignIn), its form then opened as a member's.
 *
 * Where the site lets other Leafens take it (`take`, its link's token), "가져오기" stands in that button's place: someone
 * signed in here where it may be duplicated chooses a workspace as ever, "다른 리펜으로" under them; anyone else is
 * shown how to take it to theirs (TakeGuideWindow).
 *
 * On a phone the bar keeps its title, the share button and "추가 작업" as
 * three lines (☰), at 390 and 640px: ☰ opens a sheet from the bottom over a
 * dimmed page with the bar's page links, then 검색, 복제 and 더 보기 (the
 * "⋯" menu's items) — at 768px the links and buttons sit in the bar.
 */
export function PublicSiteActions({ title, titleNamed, pictured, share = true, shareLabel, duplicate, take = "", navigation = [], onOpenPage, onSearch, onSignIn, menuToggleRef }: {
  title: string;
  /** What names the title, for its custom emoji to be drawn where it is shown (TitleWithCustomEmoji). */
  titleNamed?: NamedTitle;
  /** The page its share panel draws small. */
  pictured?: PicturedSitePage;
  /** False when the site's editor turned its share button off. */
  share?: boolean;
  /** What its share button and panel say they share, a site unless given (a form's page). */
  shareLabel?: string;
  duplicate?: { slug: string; pageId: string };
  take?: string;
  navigation?: { id: string; label: string; named?: NamedTitle; active: boolean }[];
  onOpenPage?: (pageId: string) => void;
  onSearch?: () => void;
  /** Signing in from the page itself, in place of going to this server's sign-in. */
  onSignIn?: () => void;
  menuToggleRef?: RefObject<HTMLButtonElement | null>;
}) {
  const { t } = useTranslation("publicSiteView");
  const [open, setOpen] = useState<OpenMenu>(null);
  const [workspaces, setWorkspaces] = useState<{ id: string; name: string }[] | null>(null);
  const [duplicating, setDuplicating] = useState(false);
  const [failure, setFailure] = useState("");
  const rootRef = useRef<HTMLDivElement>(null);
  const sheetRef = useRef<HTMLDivElement>(null);
  const ownToggleRef = useRef<HTMLButtonElement>(null);
  const toggleRef = menuToggleRef ?? ownToggleRef;
  const sheetOpen = open === "sheet" || open === "sheet-more";

  async function openDuplicate() {
    const session = loadSession();
    if (take && (!session || !duplicate)) { setOpen("take"); return; }
    // A visitor signs in to this server first.
    if (!session) { window.location.assign("/"); return; }
    setFailure("");
    setOpen("duplicate");
    if (workspaces) return;
    try {
      // Every workspace of the person, a window at a time: a window of fewer
      // than a full one ends them (the pages that come along are passed by).
      const listed: { id: string; name: string; guest?: boolean }[] = [];
      let cursor: string | null = null;
      for (;;) {
        const window = await api.bootstrap(session, cursor, undefined, { pageLimit: 1 });
        listed.push(...window.workspaces);
        if (window.workspaces.length < workspaceMembershipBounds.bootstrapWorkspaces || !window.hasMore || !window.nextCursor) break;
        cursor = window.nextCursor;
      }
      setWorkspaces(listed.filter((workspace) => !workspace.guest).map((workspace) => ({ id: workspace.id, name: workspace.name })));
    } catch {
      setWorkspaces([]);
    }
  }

  async function duplicateInto(workspaceId: string) {
    const session = loadSession();
    if (!session || !duplicate) return;
    setDuplicating(true);
    setFailure("");
    try {
      const pageId = await duplicatePublicPage(session, duplicate.slug, duplicate.pageId, workspaceId, new AbortController().signal);
      window.location.assign(pagesPagePath(encodeURIComponent(pageId)));
    } catch (error) {
      setFailure(t(errorField(error, "code") === "LEAFEN_PAGE_DUPLICATION_CONFLICT" ? "duplicateBusy" : "duplicateFailed"));
      setDuplicating(false);
    }
  }

  useEffect(() => {
    if (!open) return undefined;
    const onPointer = (event: PointerEvent) => {
      if (!taking && !rootRef.current?.contains(event.target as Node)) setOpen(null);
    };
    const onKey = (event: KeyboardEvent) => {
      if (event.key !== "Escape" || taking) return;
      setOpen(null);
      if (open === "sheet" || open === "sheet-more") toggleRef.current?.focus();
    };
    document.addEventListener("pointerdown", onPointer);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("pointerdown", onPointer);
      document.removeEventListener("keydown", onKey);
    };
  }, [open, toggleRef]);
  useEffect(() => {
    if (open === "sheet" || open === "sheet-more") sheetRef.current?.querySelector<HTMLElement>("[role=menuitem]")?.focus();
  }, [open]);

  const link = typeof window === "undefined" ? "" : window.location.href;
  const copies = t(take ? "take" : "duplicate");
  const taking = open === "take" || open === "take-elsewhere";
  const toggle = (menu: OpenMenu) => setOpen((current) => current === menu ? null : menu);
  const closeSheet = () => {
    setOpen(null);
    toggleRef.current?.focus();
  };

  return (
    <div ref={rootRef} className={styles.actions} data-site-actions>
      {share ? (
        <button type="button" className={styles.button} aria-label={shareLabel ?? t("shareSite")} title={shareLabel ?? t("shareSite")}
          aria-haspopup="dialog" aria-expanded={open === "share"} onClick={() => toggle("share")} data-site-share>
          <ShareSiteIcon size="regular" aria-hidden="true" />
        </button>
      ) : null}
      {/* Share, then "복제". */}
      {duplicate || take ? (
        <button type="button" className={`${styles.textButton} ${styles.wide}`} aria-label={copies} title={copies} data-worded={take ? "" : undefined}
          aria-haspopup="menu" aria-expanded={open === "duplicate"}
          onClick={() => (open === "duplicate" ? setOpen(null) : void openDuplicate())} data-site-duplicate data-site-take={take ? "" : undefined}>
          {take ? <Download size="regular" aria-hidden="true" /> : <Copy size="regular" aria-hidden="true" />}<span className={styles.textLabel}>{copies}</span>
        </button>
      ) : null}
      <button type="button" className={`${styles.button} ${styles.wide} ${styles.more}`} aria-label={t("moreActions")} title={t("moreActions")}
        aria-haspopup="menu" aria-expanded={open === "more"} onClick={() => toggle("more")} data-site-more>
        <DotsHorizontal size="regular" aria-hidden="true" />
      </button>
      <button ref={toggleRef} type="button" className={`${styles.button} ${styles.narrow}`} aria-label={t("moreActions")}
        title={t("moreActions")} aria-haspopup="menu" aria-expanded={sheetOpen}
        onClick={() => (sheetOpen ? closeSheet() : setOpen("sheet"))} data-site-sheet-toggle>
        <HamburgerIcon size="regular" aria-hidden="true" />
      </button>
      {open === "share" ? <PublicSiteSharePanel link={link} title={title} titleNamed={titleNamed} pictured={pictured} heading={shareLabel} /> : null}
      {open === "duplicate" ? (
        <div className={styles.menu} role="menu" aria-label={t("duplicateTo")} data-site-menu="duplicate">
          <div className={styles.menuLabel}>{t("duplicateTo")}</div>
          {workspaces === null ? <div className={styles.menuNote}>{t("duplicateLoading")}</div>
            : workspaces.length === 0 ? <div className={styles.menuNote}>{t("duplicateNoWorkspaces")}</div>
              : workspaces.map((workspace) => (
                <button key={workspace.id} type="button" role="menuitem" className={styles.item} disabled={duplicating}
                  onClick={() => void duplicateInto(workspace.id)} data-site-duplicate-workspace={workspace.id}>
                  {workspace.name}
                </button>
              ))}
          {take ? <button type="button" role="menuitem" className={styles.item} disabled={duplicating} onClick={() => setOpen("take-elsewhere")} data-site-take-elsewhere>
            <Download size="small" aria-hidden="true" />{t("takeElsewhere")}</button> : null}
          {duplicating ? <div className={styles.menuNote} role="status">{t("duplicating")}</div> : null}
          {failure ? <div className={styles.menuNote} role="alert" data-error>{failure}</div> : null}
        </div>
      ) : null}
      {open === "more" ? (
        <div className={styles.menu} role="menu" data-site-menu="more">
          {onSignIn ? (
            <button type="button" role="menuitem" className={styles.item} onClick={() => { setOpen(null); onSignIn(); }}>
              <SignInIcon size="regular" aria-hidden="true" />{t("signIn")}
            </button>
          ) : (
            <a role="menuitem" className={styles.item} href="/">
              <SignInIcon size="regular" aria-hidden="true" />{t("signIn")}
            </a>
          )}
        </div>
      ) : null}
      {sheetOpen ? (
        <>
          <Backdrop className={styles.sheetBackdrop} onClick={closeSheet} data-site-sheet-backdrop />
          <div ref={sheetRef} className={styles.sheet} role="menu" aria-label={t("moreActions")} data-site-sheet={open}>
            {open === "sheet" ? (
              <>
                {navigation.map((link) => (
                  <button key={link.id} type="button" role="menuitem" className={styles.sheetItem}
                    aria-current={link.active ? "page" : undefined} onClick={() => { setOpen(null); onOpenPage?.(link.id); }}>
                    <span><TitleWithCustomEmoji text={link.label} named={link.named} /></span>
                  </button>
                ))}
                {onSearch ? (
                  <button type="button" role="menuitem" className={styles.sheetItem} onClick={() => { setOpen(null); onSearch(); }}>
                    <Search size="regular" aria-hidden="true" /><span>{t("searchShort")}</span>
                  </button>
                ) : null}
                {duplicate || take ? (
                  <button type="button" role="menuitem" className={styles.sheetItem} onClick={() => void openDuplicate()}>
                    {take ? <Download size="regular" aria-hidden="true" /> : <Copy size="regular" aria-hidden="true" />}<span>{copies}</span>
                  </button>
                ) : null}
                <button type="button" role="menuitem" className={styles.sheetItem} onClick={() => setOpen("sheet-more")}>
                  <DotsHorizontal size="regular" aria-hidden="true" /><span>{t("more")}</span>
                </button>
              </>
            ) : onSignIn ? (
              <button type="button" role="menuitem" className={styles.sheetItem} onClick={() => { setOpen(null); onSignIn(); }}>
                <SignInIcon size="regular" aria-hidden="true" /><span>{t("signIn")}</span>
              </button>
            ) : (
              <a role="menuitem" className={styles.sheetItem} href="/">
                <SignInIcon size="regular" aria-hidden="true" /><span>{t("signIn")}</span>
              </a>
            )}
          </div>
        </>
      ) : null}
      {taking ? <Suspense fallback={null}><TakeGuideWindow token={take} elsewhere={open === "take-elsewhere"} onClose={() => setOpen(null)} /></Suspense> : null}
    </div>
  );
}
