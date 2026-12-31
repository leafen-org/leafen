import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { AppSelect } from "@/components/AppSelect";
import { InternalConnectionPagesPicker } from "@/components/developers/InternalConnectionPagesPicker";
import { LocalAddressHint } from "@/components/product/LocalAddressHint";
import { useProductPages } from "@/components/product/productPagesContext";
import { accessRequestErrorCodes, type PageGuestLink, type PageGuestLinkInput } from "@/accessRequestWire.generated";
import { X } from "@/icons/leafen";
import { useCopyNotice } from "@/lib/copyNotice";
import { LeafenApiError } from "@/apiTransport";
import { turnOffGuestLink } from "@/lib/guestInviteLinks";
import { isPageBusyRefusal } from "@/lib/pageBusy";
import { usePageNames } from "@/lib/pageNames";
import { useReadWhileReady } from "@/lib/useReadWhileReady";
import { untitledPageDisplayTitle } from "@/lib/pageTitle";
import { serverUrl } from "@/lib/serverOrigin";
import { userErrorText } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import { GuestInviteLinkRow } from "./GuestInviteLinkRow";
import { inviteStartRole, sharePermissionLabel } from "./TopBarSharePermissionPicker";
import own from "./TopBarShareGuestLinks.module.css";
import { errorField } from "@/lib/errorField";
import type { TurnedOff } from "@/lib/pageTurnedOff";
import { TurnedOffNote } from "./TurnedOffNote";

type Role = PageGuestLinkInput["role"];
const EXPIRY_DAYS = [1, 7, 30] as const;

/**
 * "게스트 초대 링크" in "고급" (Leafen's own, an account with a code that
 * gets in at once, page_guest_links.go): a link that lets whoever opens
 * it in as a guest of the pages chosen — this one first — with the role
 * chosen, until it expires, for one person unless it says otherwise. Its
 * code shows once, as it is made (the server keeps only its hash); the
 * page's links still usable are listed, each turned off with a press —
 * every one of them, window after window as the server gives them, since a
 * link left out lets people in unseen till it expires (2026-11-23: past
 * fifty, the oldest weren't shown). One that lets no one in as things are
 * says so and why (page_guest_link_door.go). Where the address opens on this
 * computer or network alone it says so, as every place that makes a link for
 * someone else does, while the link is made and beside it once made
 * (2026-12-28: a neighbour was sent one that opened nowhere).
 */
export function TopBarShareGuestLinks(props: { workspaceId: string; pageId: string; disabled: boolean; guestsOff: TurnedOff;
  /** Opened from the invite step's guest link row: the new link's choices show at once, in view. */
  startMaking?: boolean;
  /** The window it is in closes, as the setting that lets others open the link does. */
  onLeave(): void }) {
  const session = useProductPages()?.session;
  return session ? <GuestLinks session={session} {...props} /> : null;
}

function GuestLinks({ session, workspaceId, pageId, disabled, guestsOff, startMaking = false, onLeave }: {
  session: Session; workspaceId: string; pageId: string; disabled: boolean; guestsOff: TurnedOff; startMaking?: boolean; onLeave(): void;
}) {
  const { t } = useTranslation("topBar");
  const notice = useCopyNotice();
  const pageNames = usePageNames();
  const pages = useProductPages()?.pages;
  const [links, setLinks] = useState<PageGuestLink[] | null>(null);
  const [making, setMaking] = useState(startMaking);
  const body = useRef<HTMLDivElement>(null);
  useEffect(() => { if (startMaking) body.current?.scrollIntoView({ block: "nearest" }); }, [startMaking]);
  const [chosen, setChosen] = useState<string[]>([pageId]);
  // A new link starts at read and for one person, as an invite does (inviteStartRole): anything wider is picked.
  const [role, setRole] = useState<Role>(inviteStartRole);
  const [days, setDays] = useState<number>(7);
  const [once, setOnce] = useState(true);
  const [picking, setPicking] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  // The link just made, and whether it is for one person, as it was made. It goes with its row: turned off here, or by
  // another window or owner, or used by its one person, it lets no one in and isn't left here to copy.
  const [made, setMade] = useState<{ id: string; address: string; once: boolean } | null>(null);
  const [madeEnded, setMadeEnded] = useState(false);
  const madeNow = useRef(made);
  madeNow.current = made;
  // Each read of the links counts up, and an older one still reading on stops.
  const linksRead = useRef(0), linksShown = useRef(false);
  const load = useCallback(async (signal?: AbortSignal) => {
    const read = ++linksRead.current;
    const current = () => read === linksRead.current && !signal?.aborted;
    // Read after it was made: one made while this is read is another read's to look for.
    const madeBefore = madeNow.current;
    try {
      let list = await api.listPageGuestLinks(session, pageId, signal);
      if (!current()) return;
      let whole = list.links;
      // Read the first time they show as they come; read again, the list changes once.
      const first = !linksShown.current;
      if (first) setLinks(whole);
      while (list.nextCursor) {
        list = await api.listPageGuestLinks(session, pageId, signal, list.nextCursor);
        if (!current()) return;
        whole = [...whole, ...list.links.filter((link) => !whole.some((item) => item.id === link.id))];
        if (first) setLinks(whole);
      }
      linksShown.current = true;
      setLinks(whole);
      if (madeBefore && !whole.some((link) => link.id === madeBefore.id) && madeNow.current?.id === madeBefore.id) {
        setMade(null);
        setMadeEnded(true);
      }
    } catch {
      if (current()) setLinks((shown) => shown ?? []);
    }
  }, [session, pageId]);
  useEffect(() => {
    const controller = new AbortController();
    void load(controller.signal);
    return () => controller.abort();
  }, [load]);
  useReadWhileReady(made !== null, load);
  const title = useCallback((id: string) => {
    const page = pages?.find((candidate) => candidate.id === id);
    return (page ? pageNames.title(page) : "") || untitledPageDisplayTitle("page");
  }, [pages, pageNames]);
  const chosenSet = useMemo(() => new Set(chosen), [chosen]);
  // The chosen page other than this one that an operation holds, which a refusal names.
  const heldElsewhere = (failure: unknown) => {
    const held = isPageBusyRefusal(failure) && failure instanceof LeafenApiError ? failure.targetId ?? "" : "";
    return held !== pageId && chosen.includes(held) ? held : "";
  };
  async function make() {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      const created = await api.createPageGuestLink(session, workspaceId, {
        pageIds: chosen, role, expiresInDays: days, ...(once ? {} : { reusable: true }),
      });
      madeNow.current = { id: created.link.id, address: serverUrl(created.path), once };
      setMade(madeNow.current);
      setMadeEnded(false);
      setMaking(false);
      void load();
    } catch (failure) {
      const code = errorField(failure, "code");
      const held = heldElsewhere(failure);
      setError(code === "LEAFEN_ORGANIZATION_SHARING_SECURITY_BLOCKED" ? t("guestLinkBlocked")
        : code === accessRequestErrorCodes.guestInviteRequiresApproval ? t("guestLinkOwnersOnly")
          // A chosen page the person can't give a link to: not found, or one they can open without full access
          // (page_guest_link_page_refusal.go).
          : code === "LEAFEN_PAGE_NOT_FOUND" || code === "LEAFEN_PERMISSION_DENIED" ? t("guestLinkNoAccess")
            // A chosen page an operation holds a while is named, when it isn't this one (page_held_refusal.go).
            : held ? t("guestLinkPageHeld", { title: title(held), held: userErrorText(failure, "") })
              : userErrorText(failure, t("guestLinkFailed")));
    } finally {
      setBusy(false);
    }
  }
  async function turnOff(link: PageGuestLink) {
    try {
      await turnOffGuestLink(session, link.id);
      setMade((current) => current?.id === link.id ? null : current);
      setLinks((current) => (current ?? []).filter((item) => item.id !== link.id));
      // A list still being read may have it yet.
      void load();
    } catch (failure) {
      // One already gone, or not the person's to turn off, leaves the list as the server has it.
      const gone = errorField(failure, "code") === accessRequestErrorCodes.guestLinkNotFound;
      setError(gone ? t("guestLinkGone") : userErrorText(failure, t("guestLinkOffFailed")));
      if (gone) void load();
    }
  }
  if (guestsOff) return <TurnedOffNote what="guests" off={guestsOff} onOpen={onLeave} className={own.note} data-share-guest-links-off="" />;
  return <div ref={body} className={own.body} data-share-guest-links>
    <p className={own.note}>{t("guestLinksNote")}</p>
    {made ? <div className={own.made} data-share-guest-link-made>
      <input className={own.address} readOnly value={made.address} aria-label={t("guestLinks")} onFocus={(event) => event.currentTarget.select()} />
      <button type="button" className={own.primary} data-share-guest-link-copy
        onClick={() => void notice(made.address, t("copiedLink"))}>{t("copyLink")}</button>
      <p className={own.note}>{t(made.once ? "guestLinkShownOnceOne" : "guestLinkShownOnce")}</p>
      <LocalAddressHint session={session} address={made.address} className={own.note} onLeave={onLeave} />
    </div> : null}
    {madeEnded && !made ? <p className={own.note} role="status" data-share-guest-link-ended>{t("guestLinkMadeEnded")}</p> : null}
    {making ? <div className={own.form} data-share-guest-link-form>
      <div className={own.field}>
        <span className={own.fieldName}>{t("guestLinkPages")}</span>
        <div className={own.chips}>
          {chosen.map((id) => <span key={id} className={own.chip} data-share-guest-link-page={id}>
            <span>{title(id)}</span>
            {id === pageId ? null : <button type="button" aria-label={t("guestLinkRemovePage", { title: title(id) })}
              onClick={() => setChosen((current) => current.filter((item) => item !== id))}><X size="tiny" aria-hidden="true" /></button>}
          </span>)}
          <button type="button" className={own.add} data-share-guest-link-add onClick={() => setPicking(true)}>{t("guestLinkAddPages")}</button>
        </div>
      </div>
      <label className={own.field}>
        <span className={own.fieldName}>{t("guestLinkRole")}</span>
        <AppSelect look="value" value={role} aria-label={t("guestLinkRole")} data-share-guest-link-role=""
          onChange={(change) => setRole(change.target.value as Role)}>
          {(["edit", "comment", "view"] as const).map((value) => <option key={value} value={value}>{sharePermissionLabel(value, t)}</option>)}
        </AppSelect>
      </label>
      <label className={own.field}>
        <span className={own.fieldName}>{t("guestLinkExpiry")}</span>
        <AppSelect look="value" value={days} aria-label={t("guestLinkExpiry")} data-share-guest-link-days=""
          onChange={(change) => setDays(Number(change.target.value))}>
          {EXPIRY_DAYS.map((value) => <option key={value} value={value}>{t(`guestLinkDays${value}`)}</option>)}
        </AppSelect>
      </label>
      <label className={own.check}>
        <input type="checkbox" checked={once} data-share-guest-link-once onChange={(event) => setOnce(event.currentTarget.checked)} />
        <span>{t("guestLinkOnce")}</span>
      </label>
      <LocalAddressHint session={session} className={own.note} onLeave={onLeave} />
      <div className={own.actions}>
        <button type="button" className={own.secondary} onClick={() => { setMaking(false); setError(""); }}>{t("guestLinkCancel")}</button>
        <button type="button" className={own.primary} disabled={busy || disabled} data-share-guest-link-create onClick={() => void make()}>
          {t("guestLinkCreate")}
        </button>
      </div>
    </div> : <button type="button" className={own.open} disabled={disabled} data-share-guest-link-new
      onClick={() => { setMaking(true); setMade(null); setMadeEnded(false); setChosen([pageId]); }}>{t("guestLinkNew")}</button>}
    {error ? <p className={own.error} role="alert" data-share-guest-link-error>{error}</p> : null}
    {(links ?? []).map((link) => <GuestInviteLinkRow key={link.id} link={link} disabled={disabled} onTurnOff={(off) => void turnOff(off)} />)}
    {links?.some((link) => link.revocable) ? <p className={own.note} data-share-guest-links-stay>{t("guestLinkTurnOffStays")}</p> : null}
    {/* A link lets people into one workspace: only its pages are offered (the server refuses another's). */}
    {picking ? <InternalConnectionPagesPicker session={session} chosen={chosenSet} title={t("guestLinkPickTitle")} workspaceId={workspaceId}
      toggle={async (id, add) => setChosen((current) => add ? [...current, id] : current.filter((item) => item !== id || item === pageId))}
      onChanged={() => undefined} onClose={() => setPicking(false)} /> : null}
  </div>;
}
