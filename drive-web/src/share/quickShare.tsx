// What stands beside a file's Share button, as the original's: while someone
// waits for an answer to their request a dot is on the button, and under the
// arrow beside it are the quick things — answer the request, copy the link,
// mail the file — and who can open it now.
import { useEffect, useState } from "react";
import { api, type AccessProposal, type DriveFile } from "../api";
import { useActions } from "../files/actions";
import { t } from "../i18n";
import type { MenuItem } from "../Menu";
import { useDrive } from "../state";
import { openedTo, useOrganization } from "./GeneralAccess";
import { LetterPage } from "./Letter";
import { sharingApi } from "./sharingApi";

type Beside = Awaited<ReturnType<typeof sharingApi.beside>>;

/** Opens a letter that mails a file to the people it is shared with — those of `only`'s addresses, where given — or, for someone who may not share it, the link to send. */
export function useEmailFile(): (file: DriveFile, only?: string[]) => void {
  const { openDialog, fail } = useDrive();
  const actions = useActions();
  return (file, only) =>
    file.capabilities?.canShare !== false
      ? void api.permissions(file.id).then(({ permissions }) => openDialog(<LetterPage item={file}
        people={permissions.filter((perm) => !perm.pendingInvite && (!only || only.includes(perm.emailAddress ?? "")))} title={t("share.letterTitle")} />), fail)
      : actions.share(file);
}

/** A file's quick sharing: its menu, how many wait for access, and whether people outside can open it. */
export function useQuickShare(file: DriveFile | null): { items: MenuItem[]; waiting: number; outside: boolean } {
  const { tick, settings } = useDrive();
  const email = useEmailFile();
  const actions = useActions();
  const organization = useOrganization();
  const [requests, setRequests] = useState<AccessProposal[]>([]);
  const [beside, setBeside] = useState<Beside>({});
  const id = file?.id;
  const mayShare = file?.capabilities?.canShare !== false;
  useEffect(() => {
    setRequests([]);
    setBeside({});
    if (!id) return;
    let live = true;
    if (mayShare) api.proposals(id).then((answer) => live && setRequests(answer.accessProposals), () => undefined);
    sharingApi.beside(id).then((answer) => live && setBeside(answer), () => undefined);
    return () => {
      live = false;
    };
  }, [id, mayShare, tick]);
  if (!file) return { items: [], waiting: 0, outside: false };
  const general = beside.leafenGeneral?.type;
  const who = general === "anyone" ? t("share.anyone") : general === "domain" ? openedTo(beside.leafenGeneral ?? {}, organization) : t(file.shared ? "share.someCanOpen" : "share.onlyYou");
  const answer: MenuItem[] = requests.length ? [{ label: t("share.requestsCount", { count: requests.length }), icon: "share", onSelect: () => actions.share(file, requests[0].proposalId) }] : [];
  return {
    items: [
      ...answer,
      { label: t("share.copyLink"), icon: "link", onSelect: () => void actions.copyLink([file]) },
      // A file of one's own alone has no one to mail it to.
      ...(file.shared ? [{ label: t("share.emailFile"), icon: "mail" as const, onSelect: () => email(file) }] : []),
      "separator",
      { label: who, icon: general === "anyone" ? "globe" : general === "domain" ? "building" : file.shared ? "people" : "lock", disabled: !mayShare, onSelect: () => actions.share(file) },
    ],
    waiting: requests.length,
    // Whether such a file is marked is the organization's to say.
    outside: beside.leafenOutside === true && settings.organization.highlightExternalFiles !== false,
  };
}
