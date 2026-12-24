// The sharing window for one item or several: whom to add, who has access and
// their roles, general access, and behind them the page to add people, the
// settings, a request for access and a letter to those with access. Changes to
// people's roles, and those of the folders above that give them access once
// asked, wait for Save, which closes the window; general access and
// the settings change at once. Who has access is read again before a change is
// said to be made: where someone, or a link, has more yet than was chosen, by a
// folder above that changed meanwhile, that is said, and the window stays.
// Someone who may not share the items sends their link, or asks the owner to
// share them. Sharing closes the window, but where
// those invited at an address got no mail (serverReach.tsx): then it shows who
// has access, their rows holding the links to hand on, as the documents' share
// window stays open on them.
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { copyText } from "@leafen/shared-web/copyText";
import { api, ApiError, type AccessProposal, type DriveFile, type Permission } from "../api";
import { eachItem, told } from "../files/each";
import { t } from "../i18n";
import { namesTogether } from "../i18n/joined";
import { Icon } from "../icons";
import { useDrive } from "../state";
import { AccessRequest } from "./AccessRequest";
import { AddPeople } from "./AddPeople";
import { GeneralAccess, ViewersNote } from "./GeneralAccess";
import { LetterPage } from "./Letter";
import { Confirm, Discard, LearnMore, PartTitle, ShareWindow } from "./parts";
import { ParentAsk, type ParentTree } from "./ParentAsk";
import { PeopleAccess } from "./PeopleAccess";
import { PeopleField, type Chip } from "./PeopleField";
import { roleName } from "./roles";
import { SendLink } from "./SendLink";
import { invitedNotice, ReachNote, useInvitationMail } from "./serverReach";
import { ShareSettings } from "./ShareSettings";
import { addressed, holdersOf, inShareOrder, isFolder, keptOut, linksOf, readAccess, saveChanges, stillHeld, type Access, type Change } from "./sharing";
import "./share.css";

/** `answered`: come to from a request's answer, to see who has access now: no field takes the keyboard. */
type Page = { kind: "main"; answered?: boolean } | { kind: "add"; chips: Chip[] } | { kind: "settings" } | { kind: "letter" } | { kind: "request"; request: AccessProposal };
/** What a change left that it was to take, in who has access as it is read afterwards, in words; null where it took it all. */
export type Left = (read: Access) => string | null;
/**
 * `tree`: asked over a folder and its item before access from above goes or gets less; `waits`: `run` only puts the
 * change among those to save, as a person's.
 */
export type Ask = { run: () => Promise<unknown>; waits?: boolean; left?: Left } & ({ tree: ParentTree } | { tree?: undefined; title: string; body: string; yes: string });

/** `request`: opened on a request for access, its answer leading on to who has access. */
export function ShareDialog({ files: given, request: first }: { files: DriveFile[]; request?: string }) {
  const { closeDialog, notify, fail, refresh, about } = useDrive();
  const [files, setFiles] = useState(() => inShareOrder(given));
  const [access, setAccess] = useState<Access | null>(null);
  const [out, setOut] = useState<Permission[]>([]);
  const [requests, setRequests] = useState<AccessProposal[]>([]);
  const [hidden, setHidden] = useState(false);
  const [page, setPage] = useState<Page>({ kind: "main" });
  const [changes, setChanges] = useState<Map<string, Change>>(new Map());
  const [ask, setAsk] = useState<Ask | null>(null);
  const answer = () => setAsk(null);
  const [leaving, setLeaving] = useState(false);
  const [busy, setBusy] = useState(false);
  const answered = useRef(false);
  const mail = useInvitationMail();
  const mayShare = files.every((file) => file.capabilities?.canShare !== false);
  const single = files.length === 1 ? files[0] : null;

  const load = useCallback(async () => {
    const fresh = inShareOrder(await Promise.all(given.map((file) => api.oneOf(file.id))));
    setFiles(fresh);
    if (!fresh.every((file) => file.capabilities?.canShare !== false)) return;
    const read = await readAccess(fresh);
    setAccess(read);
    // A change waits only for a row still listed: one who left meanwhile, or came by their invitation and is listed as themselves, has none.
    const listed = new Set(holdersOf(fresh, read, undefined).map((holder) => holder.key));
    const keep = () => setChanges((now) => (now.size && [...now.keys()].some((key) => !listed.has(key)) ? new Map([...now].filter(([key]) => listed.has(key))) : now));
    if (fresh.length > 1) return keep();
    const [file] = fresh;
    const outside = file.inheritedPermissionsDisabled ? await keptOut(file, read.get(file.id) ?? []).catch(() => []) : [];
    setOut(outside);
    outside.forEach((perm) => listed.add(perm.id));
    keep();
    const { accessProposals } = await api.proposals(file.id).catch(() => ({ accessProposals: [] }));
    setRequests(accessProposals);
    const opened = first && !answered.current ? (accessProposals.find((each) => each.proposalId === first) ?? accessProposals[0]) : undefined;
    if (opened) setPage({ kind: "request", request: opened });
  }, [given, first]);
  useEffect(() => {
    load().catch(fail);
  }, [load, fail]);

  const me = about.user.permissionId;
  const holders = useMemo(() => (access ? holdersOf(files, access, me) : null), [files, access, me]);
  /** Does something at once and reads who has access again; `left`: what is said instead where that shows the change didn't take all it was to. */
  const now = async (work: () => Promise<unknown>, said = t("share.updated"), left?: Left) => {
    setBusy(true);
    let words = "";
    try {
      // A work may say more than the line it was given: what it couldn't do.
      const line = await work();
      // An empty line: a change nothing is told of.
      words = typeof line === "string" ? line : said;
      if (words && !left) notify(words);
    } catch (error) {
      fail(error);
    }
    try {
      // Who has access before the rest of the window, which what is said of it doesn't wait for.
      if (words && left) {
        const read = await readAccess(files);
        setAccess(read);
        notify(left(read) ?? words);
      }
      await load();
    } catch (error) {
      fail(error);
    }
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
    if (!left.size) {
      // Read again before it is said to be done. Whoever took their own access away may read it no more.
      const over = await readAccess(files).then(
        (now) => stillHeld(files, holders ?? [], changes, now),
        (error: unknown) => (error instanceof ApiError && (error.status === 403 || error.status === 404) ? null : (fail(error), undefined)),
      );
      if (over === null) return finish();
      if (over) notify(over.above ? t("share.stillHas", { who: namesTogether(over.names) }) : t("share.changedMeanwhile"));
    }
    setChanges(left);
    const read = await load().then(() => true, (error: unknown) => (fail(error), false));
    // Refused as a row no longer there, who has access changed meanwhile: told so over the list read again, not as an item gone.
    if (read && why instanceof ApiError && why.reason === "notFound") notify(t("share.changedMeanwhile"));
    else if (left.size) fail(why);
    refresh();
    setBusy(false);
  };
  const copyLinks = () => void copyText(linksOf(files)).then((copied) => copied && notify(t("toast.linkCopied")));
  const title = single ? t("share.title", { name: fileNameInLine(single.name) }) : t(files.every(isFolder) ? "share.titleFolders" : files.some(isFolder) ? "share.titleItems" : "share.titleFiles", { count: files.length });
  const back = () => setPage({ kind: "main" });
  // A shared drive's managers set its items' own.
  const mayChange = files.some((file) => file.ownedByMe || file.capabilities?.canChangeItemDownloadRestriction);

  if (!mayShare) return <SendLink files={files} title={title} onCopy={copyLinks} />;
  if (page.kind === "add") {
    return <AddPeople files={files} title={title} first={page.chips} access={access} onBack={back} onSettings={mayChange ? () => setPage({ kind: "settings" }) : undefined} onCopy={copyLinks} onShared={shared} />;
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
          // The sharing window again, with who has access now.
          answered.current = true;
          notify(t(granted ? "share.updated" : "share.denied"));
          refresh();
          setPage({ kind: "main", answered: true });
          load().catch(fail);
        }}
      />
    );
  }

  const request = requests[0];
  const pending = changes.size > 0;
  const settled = page.kind === "main" && page.answered === true;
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
        onClose={pending ? () => setLeaving(true) : undefined} start={settled ? "window" : undefined}
        title={title} lead={lead} note={<ViewersNote files={files} access={access} />} onSettings={mayChange ? () => setPage({ kind: "settings" }) : undefined}
        foot={
          <>
            {pending && <em className="share-waiting">{t("share.pendingChanges")}</em>}
            <button className="share-pill filled" disabled={busy} onClick={() => (pending ? void save() : closeDialog())}>
              {t(pending ? "share.save" : "share.done")}
            </button>
          </>
        }
      >
        <PartTitle name="people" />
        <PeopleField label={t("share.add")} chips={[]} onChips={(chips) => setPage({ kind: "add", chips })} focus={!pending && !settled} />
        {limited && (
          <div className="share-note share-limited">
            <Icon name="limited" size={20} /> <span>{t("share.limitedBanner")} <LearnMore /></span>
          </div>
        )}
        <PeopleAccess
          files={files} holders={holders} keptOut={limited ? out : null} changes={changes} onChanges={setChanges} onAsk={setAsk} onLetter={single ? () => setPage({ kind: "letter" }) : undefined}
          me={about.user}
        />
        <PartTitle name="link" />
        <GeneralAccess files={files} access={access} busy={busy} onNow={now} onAsk={setAsk} />
        <button className="share-pill share-link" onClick={copyLinks}>
          <Icon name="link" size={18} /> {t("share.copyLink")}
        </button>
        <ReachNote />
      </ShareWindow>
      {leaving && <Discard onNo={() => setLeaving(false)} onYes={closeDialog} />}
      {/* What changes of a person's access from above waits among the changes, back in the window, for Save; of a link's it changes at once. */}
      {ask?.tree && <ParentAsk tree={ask.tree} busy={busy} onNo={answer} onYes={() => (ask.waits ? (answer(), void ask.run()) : void now(ask.run, undefined, ask.left).then(answer))} />}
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
