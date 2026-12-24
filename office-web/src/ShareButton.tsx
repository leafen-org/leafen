// Share at an editor's head: the button opens the drive's share window for the
// file, with a dot while someone waits for an answer to their request for
// access, and the arrow beside it has the quick things — answer the request,
// copy the link, mail the file — and who can open the file now. And the mark by
// the file's name where someone outside the organization can open it.
import { useCallback, useEffect, useState } from "react";
import { copyText } from "@leafen/shared-web/copyText";
import { serverUrl } from "@leafen/shared-web/serverOrigin";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { CaretDownIcon, EnvelopeIcon, LinkIcon, LockIcon, PeopleIcon } from "@leafen/shared-web/icons";
import { fromStart, sidesOf } from "@leafen/shared-web/readingSides";
import type { ListAccessProposalsResponse } from "./accessProposalsWire.generated";
import { answer } from "./api";
import type { DriveDialogKind } from "./DriveDialog";
import { driveSettings, STARTING } from "./driveSettings";
import { t } from "./i18n";
import { Menu, type MenuItem } from "./Menu";
import type { DriveFacts } from "./wopi";
import "./share-button.css";

/** What the drive says of who opens the file. */
export type Sharing = { canShare: boolean; shared: boolean; general: "restricted" | "domain" | "anyone"; organization: string; outside: boolean; waiting: number };

type Told = Pick<DriveFacts, "shared" | "capabilities" | "leafenOutside" | "leafenGeneral">;
const told = async <T,>(address: string): Promise<T> => answer<T>(await fetchSignedIn(`/drive/v3/${address}`));

/** What the editor read of the file as it opened it, for the Share button's first reading: given once it has come. */
type Opening = { facts: Promise<DriveFacts>; give: (facts: DriveFacts) => void; taken: boolean };
function opening(): Opening {
  let give: (facts: DriveFacts) => void = () => undefined;
  const facts = new Promise<DriveFacts>((done) => (give = done));
  return { facts, give, taken: false };
}

/**
 * The file's sharing, read anew each time `turn` changes: a window that may have changed it closed. The first
 * reading takes who opens the file from what the editor read of it as it opened it (`known`, once it has come)
 * rather than asking the drive again; what else it reads it asks at once.
 */
export function useSharing(fileId: string, turn: number, known: DriveFacts | null): Sharing | null {
  const [sharing, setSharing] = useState<Sharing | null>(null);
  const [first] = useState(opening);
  useEffect(() => void (known && first.give(known)), [first, known]);
  useEffect(() => {
    let live = true;
    const file = `files/${encodeURIComponent(fileId)}`;
    const ask = () => told<Told>(`${file}?supportsAllDrives=true&fields=shared,capabilities(canShare),leafenOutside,leafenGeneral(type)`);
    const given = first.taken ? null : first;
    first.taken = true;
    const read = async () => {
      const [facts, about, settings] = await Promise.all([
        given ? given.facts.then((facts) => ("shared" in facts ? facts : ask())) : ask(),
        told<{ leafenOrganization?: { name?: string } }>("about?fields=leafenOrganization"),
        driveSettings(STARTING),
      ]);
      const canShare = facts.capabilities?.canShare !== false;
      const requests = canShare ? await told<ListAccessProposalsResponse>(`${file}/accessproposals`).catch(() => ({ accessProposals: [] })) : null;
      if (!live) return;
      setSharing({
        canShare,
        shared: facts.shared === true,
        general: facts.leafenGeneral?.type ?? "restricted",
        organization: about.leafenOrganization?.name || t("share.organization"),
        outside: facts.leafenOutside === true && settings.organization?.highlightExternalFiles === true,
        waiting: requests?.accessProposals.length ?? 0,
      });
    };
    // Without it the button still opens the window, which says what is wrong.
    read().catch(() => undefined);
    return () => {
      live = false;
    };
  }, [first, fileId, turn]);
  return sharing;
}

export function ShareButton({ fileId, sharing, onOpen, onTold }: { fileId: string; sharing: Sharing | null; onOpen: (which: DriveDialogKind) => void; onTold: (text: string) => void }) {
  const [menu, setMenu] = useState<{ x: number; y: number } | null>(null);
  const close = useCallback(() => setMenu(null), []);
  // The link others open, at the server's public address, copied the one way (or shown to copy by hand).
  const copy = () => copyText(serverUrl(`/drive/file/d/${encodeURIComponent(fileId)}/view`)).then((copied) => onTold(t(copied ? "share.linkCopied" : "share.linkNotCopied")));
  const who = !sharing
    ? ""
    : sharing.general === "anyone" ? t("share.anyone") : sharing.general === "domain" ? sharing.organization : t(sharing.shared ? "share.someCanOpen" : "share.onlyYou");
  const items: MenuItem[] = [
    ...(sharing?.waiting ? [{ label: t("share.requestsCount", { count: sharing.waiting }), icon: <PeopleIcon size={16} />, onSelect: () => onOpen("request") }] : []),
    { label: t("share.copyLink"), icon: <LinkIcon size={16} />, onSelect: () => void copy() },
    ...(sharing?.shared ? [{ label: t("share.emailFile"), icon: <EnvelopeIcon size={16} />, onSelect: () => onOpen("letter") }] : []),
    ...(who ? (["separator", { label: who, disabled: !sharing?.canShare, onSelect: () => onOpen("share") }] as MenuItem[]) : []),
  ];
  return (
    <span className="share-split">
      <button className="pill primary" aria-label={t("editor.share")} onClick={() => onOpen("share")}>
        {sharing && (sharing.shared ? <PeopleIcon size={18} /> : <LockIcon size={18} />)}
        <span className="share-word">{t("editor.share")}</span>
        {sharing?.waiting ? <span className="share-dot" role="img" aria-label={t("share.requestsCount", { count: sharing.waiting })} /> : null}
      </button>
      <button
        className="pill primary share-more" aria-label={t("share.quick")} title={t("share.quick")} aria-haspopup="menu" aria-expanded={menu !== null}
        onClick={(event) => {
          const box = event.currentTarget.getBoundingClientRect();
          setMenu({ x: fromStart(sidesOf(box).end - 240), y: box.bottom + 4 });
        }}
      >
        <CaretDownIcon size={14} />
      </button>
      {menu && <Menu items={items} x={menu.x} y={menu.y} onClose={close} />}
    </span>
  );
}

/** The mark of a file people outside the organization can open; pressed, it says what that means. */
export function OutsideMark() {
  const [open, setOpen] = useState(false);
  useEffect(() => {
    if (!open) return;
    const key = (event: KeyboardEvent) => event.key === "Escape" && setOpen(false);
    window.addEventListener("keydown", key);
    return () => window.removeEventListener("keydown", key);
  }, [open]);
  return (
    <span className="outside-mark">
      <button aria-expanded={open} onClick={() => setOpen(true)}>{t("share.outside")}</button>
      {open && (
        <>
          <div className="outside-away" onMouseDown={() => setOpen(false)} />
          <div className="outside-said" role="dialog" aria-label={t("share.outside")}>
            <strong>{t("share.outsideSaid")}</strong>
            <span>{t("share.outsideCare")}</span>
            <button className="link-button" autoFocus onClick={() => setOpen(false)}>{t("share.understood")}</button>
          </div>
        </>
      )}
    </span>
  );
}
