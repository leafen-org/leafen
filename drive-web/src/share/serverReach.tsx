// What the sharing windows say of this server, from what it is
// (shared-web serverFacts.ts, which every app's sharing and inviting windows
// read): whether an invitation to an address with no account here goes by
// mail — none where the server sends no mail, and one without its link where
// it has no public address others open, as the documents' and the messenger's
// invitations go (internal/drive/v3/visitors.go) —, and who can open the links
// the window hands on. Where the mail doesn't go, or goes without its link,
// the window says so after sharing and on the invited person's row, with their
// invitation's link to copy, as the documents' share window does; where only
// this computer or its network opens the server, it says so under who has
// access, in the documents' words.
import { inviteMail, reachSaid, type ServerFacts, useServerFacts } from "@leafen/shared-web/serverFacts";
import { useServerAdministrator } from "@leafen/shared-web/serverAdministrator";
import { copyText } from "@leafen/shared-web/copyText";
import { t } from "../i18n";
import { Icon } from "../icons";
import { useDrive } from "../state";
import { leaveFor } from "../shell/openPlace";
import { sharingApi } from "./sharingApi";
import { namesTogether } from "../i18n/joined";

/** What becomes of the mail of an invitation the drive makes to an address (serverFacts inviteMail): null until the server's facts are read. */
export type InvitationMail = "sent" | "sentWithoutLink" | "notSent";

export function invitationMail(facts: ServerFacts | null): InvitationMail | null {
  if (!facts) return null;
  return inviteMail(facts.mailSends) as InvitationMail;
}

/** Whether the server's invitations by address go by mail, as the window is open: null until read. */
export function useInvitationMail(): InvitationMail | null {
  return invitationMail(useServerFacts());
}

/** What the window says once it invited people at addresses whose invitations went by no mail, or by one without its link. */
export function invitedNotice(names: string[], mail: InvitationMail): string {
  return t(mail === "notSent" ? "share.invitedUnmailed" : "share.invitedUnlinked", { name: namesTogether(names) });
}

/** The hint under the people being added, by whether an invitation by address would go by mail. */
export function invitedHint(notify: boolean, mail: InvitationMail | null): string {
  if (!notify) return t("share.waitingNote");
  return mail === "notSent" ? t("share.invitedNoteNoMail") : mail === "sentWithoutLink" ? t("share.invitedNoteNoLink") : t("share.invitedNote");
}

/**
 * The line under a waiting invitation's address where its mail didn't go, or
 * went without its link, as the documents' row says it: which, and its link to
 * copy, the way to let them in — in place of the address, which is the row's
 * name.
 */
export function UnmailedInvitation({ itemId, permissionId, mail }: { itemId: string; permissionId: string; mail: InvitationMail }) {
  const { notify, fail } = useDrive();
  const copy = () => void sharingApi.invitationLink(itemId, permissionId).then(async (link) => void ((await copyText(link)) && notify(t("toast.linkCopied"))), fail);
  return (
    <span className="share-under wrap">
      {t(mail === "sentWithoutLink" ? "share.emailNoLink" : "share.emailNotSent")}{" · "}
      <button type="button" className="learn-more share-invitation-copy" onClick={copy}>{t("share.copyInvitation")}</button>
    </span>
  );
}

/** Who can open the links of a server only its computer or its network opens, and for its administrator the way to let others. */
export function ReachNote() {
  const facts = useServerFacts();
  const administrator = useServerAdministrator();
  const said = facts ? reachSaid(facts.reach) : null;
  if (!said) return null;
  return (
    <div className="share-note share-reach" role="note">
      <Icon name="info" size={20} />
      <span>
        {said.line}
        {administrator && <> <button type="button" className="learn-more" onClick={() => leaveFor(said.href)}>{said.fix}</button></>}
      </span>
    </div>
  );
}
