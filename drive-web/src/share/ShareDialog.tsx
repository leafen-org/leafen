// The sharing window, as the original's, for one item or several: whom to
// add, who has access and their roles, general access, and behind them the
// page to add people, the settings, a request for access and a letter to
// those with access. Changes to people's roles wait for Save, which closes
// the window; general access and the settings change at once. Someone who
// may not share the items sends their link, or asks the owner to share them.
// Sharing closes the window, but where those invited at an address got no
// mail (serverReach.tsx): then it shows who has access, their rows holding
// the links to hand on, as the documents' share window stays open on them.
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { copyText } from "@leafen/shared-web/copyText";
import { api, type AccessProposal, type DriveFile, type Permission } from "../api";
import { eachItem, told } from "../files/each";
import { t } from "../i18n";
import { Icon } from "../icons";
import { useDrive } from "../state";
import { AccessRequest } from "./AccessRequest";
import { AddPeople } from "./AddPeople";
import { GeneralAccess, ViewersNote } from "./GeneralAccess";
import { LetterPage } from "./Letter";
import { Confirm, Discard, LearnMore, ShareWindow } from "./parts";
import { ParentAsk, type ParentTree } from "./ParentAsk";
import { PeopleAccess } from "./PeopleAccess";
import { PeopleField, type Chip } from "./PeopleField";
import { roleName } from "./roles";
import { SendLink } from "./SendLink";
import { invitedNotice, ReachNote, useInvitationMail } from "./serverReach";
import { ShareSettings } from "./ShareSettings";
import { addressed, holdersOf, isFolder, keptOut, linksOf, readAccess, saveChanges, type Access, type Change } from "./sharing";
import "./share.css";

type Page = { kind: "main" } | { kind: "add"; chips: Chip[] } | { kind: "settings" } | { kind: "letter" } | { kind: "request"; request: AccessProposal };
export type Ask = { title: string; body: string; yes: string; run: () => Promise<unknown>; /** Asked over a folder and its item, as the original asks before access from above goes. */ tree?: ParentTree };

/** `request`: opened on a request for access, its answer leading on to who has access. */
export function ShareDialog({ files: given, request: first }: { files: DriveFile[]; request?: string }) {
  const { closeDialog, notify, fail, refresh, about } = useDrive();
  const [files, setFiles] = useState(given);
  const [access, setAccess] = useState<Access | null>(null);
  const [out, setOut] = useState<Permission[]>([]);
  const [requests, setRequests] = useState<AccessProposal[]>([]);
  const [hidden, setHidden] = useState(false);
  const [page, setPage] = useState<Page>({ kind: "main" });
  const [changes, setChanges] = useState<Map<string, Change>>(new Map());
  const [ask, setAsk] = useState<Ask | null>(null);
  const [leaving, setLeaving] = useState(false);
  const [busy, setBusy] = useState(false);
  const answered = useRef(false);
  const mail = useInvitationMail();
  const mayShare = files.every((file) => file.capabilities?.canShare !== false);
  const single = files.length === 1 ? files[0] : null;

  const load = useCallback(async () => {
    const fresh = await Promise.all(given.map((file) => api.oneOf(file.id)));
    setFiles(fresh);
    if (!fresh.every((file) => file.capabilities?.canShare !== false)) return;
    const read = await readAccess(fresh);
    setAccess(read);
    if (fresh.length > 1) return;
    const [file] = fresh;
    setOut(file.inheritedPermissionsDisabled ? await keptOut(file, read.get(file.id) ?? []).catch(() => []) : []);
    const { accessProposals } = await api.proposals(file.id).catch(() => ({ accessProposals: [] }));
    setRequests(accessProposals);
    const opened = first && !answered.current ? (accessProposals.find((each) => each.proposalId === first) ?? accessProposals[0]) : undefined;
    if (opened) setPage({ kind: "request", request: opened });
  }, [given, first]);
  useEffect(() => {
    load().catch(fail);
  }, [load, fail]);

  const holders = useMemo(() => (access ? holdersOf(files, access) : null), [files, access]);
  /** Does something at once and reads who has access again. */
  const now = async (work: () => Promise<unknown>, said = t("share.updated")) => {
    setBusy(true);
    try {
      // A work may say more than the line it was given: what it couldn't do.
      const line = await work();
      // An empty line: a change the original tells nothing of.
      const words = typeof line === "string" ? line : said;
      if (words) notify(words);
    } catch (error) {
      fail(error);
    }
    await load().catch(fail);
    refresh();
    setBusy(false);
  };
  const finish = () => {
    refresh();
    closeDialog();
    notify(t("share.updated"));
  };
  /** Shared from the page to add people: closed, or back at who has access where those invited got no mail. */
  const shared = (unmailed: string[]) => {
    if (!unmailed.length || !mail || mail === "sent") return finish();
    setPage({ kind: "main" });
    refresh();
    load().catch(fail);
    notify(invitedNotice(unmailed, mail));
  };
  const save = async () => {
    setBusy(true);
    // Those kept out of a limited folder are let in again by a share of its own.
    const added = out.filter((perm) => changes.get(perm.id)?.role);
    const { failed } = await saveChanges(files, holders ?? [], changes);
    const left = new Map(failed.map(({ item }) => [item.holder.key, item.change]));
    let why = failed[0]?.error;
    for (const perm of added) {
      const role = changes.get(perm.id)?.role as Permission["role"];
      await api.share(files[0].id, { type: perm.type, role, ...addressed(perm) }, { sendNotificationEmail: false })
        .catch((error: unknown) => (left.set(perm.id, { role }), (why ??= error)));
    }
    if (!left.size) return finish();
    setChanges(left);
    fail(why);
    await load().catch(fail);
    refresh();
    setBusy(false);
  };
  const copyLinks = () => void copyText(linksOf(files)).then((copied) => copied && notify(t("toast.linkCopied")));
  const title = single ? t("share.title", { name: fileNameInLine(single.name) }) : t(files.every(isFolder) ? "share.titleFolders" : files.some(isFolder) ? "share.titleItems" : "share.titleFiles", { count: files.length });
  const back = () => setPage({ kind: "main" });
  const mayChange = files.some((file) => file.ownedByMe || file.capabilities?.canChangeItemDownloadRestriction || (isFolder(file) && file.driveId));

  if (!mayShare) return <SendLink files={files} title={title} onCopy={copyLinks} />;
  if (page.kind === "add") {
    return <AddPeople files={files} title={title} first={page.chips} onBack={back} onSettings={mayChange ? () => setPage({ kind: "settings" }) : undefined} onCopy={copyLinks} onShared={shared} />;
  }
  if (page.kind === "settings") return <ShareSettings files={files} busy={busy} onBack={back} onChange={(patch, said = t("share.updated")) => now(async () => {
    // Each file as eachItem does many: the others go on past one refused, and those are told.
    const { done, failed } = await eachItem(files, (file) => api.update(file.id, patch(file)));
    if (!done.length && failed.length) throw failed[0].error;
    return told(said, failed);
  }, said)} />;
  if (page.kind === "letter" && single) return <LetterPage item={single} people={(access?.get(single.id) ?? []).filter((perm) => !perm.pendingInvite)} title={t("share.letterTitle")} onBack={back} />;
  if (page.kind === "request" && single) {
    return (
      <AccessRequest
        file={single} request={page.request} onBack={() => (answered.current = true, back())}
        onAnswered={(granted) => {
          // As the original's: the sharing window again, with who has access now.
          answered.current = true;
          notify(t(granted ? "share.updated" : "share.denied"));
          refresh();
          back();
          load().catch(fail);
        }}
      />
    );
  }

  const request = requests[0];
  const pending = changes.size > 0;
  const limited = single?.inheritedPermissionsDisabled === true;
  let lead: ReactNode = null;
  if (request && !hidden) {
    lead = (
      <div className="share-band">
        <span className="grow">{requestLine(request)}</span>
        <button className="text-button" onClick={() => setPage({ kind: "request", request })}>
          {t("share.review")}
        </button>
        <button className="icon-button small" aria-label={t("dialog.close")} onClick={() => setHidden(true)}>
          <Icon name="close" size={18} />
        </button>
      </div>
    );
  }
  return (
    <>
      <ShareWindow
        onClose={pending ? () => setLeaving(true) : undefined}
        title={title} lead={lead} note={<ViewersNote files={files} access={access} />} onSettings={mayChange ? () => setPage({ kind: "settings" }) : undefined}
        foot={
          <>
            <button className="share-pill" onClick={copyLinks}>
              <Icon name="link" size={18} /> {t("share.copyLink")}
            </button>
            <span className="grow" />
            {pending && <em className="share-waiting">{t("share.pendingChanges")}</em>}
            <button className="share-pill filled" disabled={busy} onClick={() => (pending ? void save() : closeDialog())}>
              {t(pending ? "share.save" : "share.done")}
            </button>
          </>
        }
      >
        <PeopleField label={t("share.add")} chips={[]} onChips={(chips) => setPage({ kind: "add", chips })} focus={!pending} />
        {limited && (
          <div className="share-note share-limited">
            <Icon name="limited" size={20} /> <span>{t("share.limitedBanner")} <LearnMore /></span>
          </div>
        )}
        <PeopleAccess
          files={files} holders={holders} keptOut={limited ? out : null} changes={changes} onChanges={setChanges} onAsk={setAsk} onLetter={single ? () => setPage({ kind: "letter" }) : undefined}
          me={about.user}
        />
        <GeneralAccess files={files} access={access} busy={busy} onNow={now} onAsk={setAsk} />
        <ReachNote />
      </ShareWindow>
      {leaving && <Discard onNo={() => setLeaving(false)} onYes={closeDialog} />}
      {ask?.tree && <ParentAsk tree={ask.tree} busy={busy} onNo={() => setAsk(null)} onYes={() => void now(ask.run).then(() => setAsk(null))} />}
      {ask && !ask.tree && (
        <Confirm title={ask.title} yes={ask.yes} no={t("share.no")} busy={busy} onNo={() => setAsk(null)} onYes={() => void now(ask.run).then(() => setAsk(null))}>
          <p>{ask.body}</p>
        </Confirm>
      )}
    </>
  );
}

/** What a request asks for, in a line, as the window that answers it says it: the role by its name. */
export function requestLine(request: AccessProposal): string {
  const name = request.requesterDisplayName || request.requesterEmailAddress;
  const asked = request.rolesAndViews[0]?.role ?? "reader";
  if (request.recipientDisplayName) return t("share.requestForLine", { name, whom: request.recipientDisplayName, role: roleName(asked) });
  return t("share.requestRoleLine", { name, role: roleName(asked) });
}
