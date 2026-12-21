// A channel's details' Settings tab, as Slack's: its name to edit, its
// members' names to copy, making it private and archiving it for everyone
// (each asked first, with what it means), who may post there and begin a
// huddle, its message history (as the workspace lets the reader), the
// organizations of other servers it is shared with — or, shared with none,
// adding people of other organizations by their email or sharing it with
// them by a link anyone may take for 14 days (ShareLink.tsx) —, who changes
// its tabs and whether the reader is told of someone mentioned who isn't
// there (ChannelHabits.tsx), and deleting it. What Slack's tab also holds —
// AI notes — comes with what it sets.
import { useState } from "react";

import { act } from "./act";
import { callMethod } from "./api";
import type { Info } from "./ChannelEdit";
import { useFrontline, useGuest } from "./guest";
import { ChannelHabits } from "./ChannelHabits";
import { ChannelOrganizations } from "./ChannelOrganizations";
import { ChannelPermissions, DeleteChannel } from "./ChannelPermissions";
import { useChannelRules } from "./channelRules";
import { Confirm } from "./Confirm";
import { whyWords } from "./FailedLine";
import { useCopied } from "./copy";
import { CopyEmails } from "./GroupSettings";
import { MessageHistory } from "./MessageHistory";
import * as I from "./icons";
import type { Choice } from "./PeoplePicker";
import { ShareLinkWindow } from "./ShareLink";
import type { Words } from "./words";

export function ChannelSettings(props: {
  t: Words;
  channel: Pick<Info, "id" | "name" | "is_general" | "is_private" | "is_archived" | "is_frozen" | "connected_team_ids" | "conversation_host_id" | "context_team_id">;
  workspace: string;
  memberNames: string[];
  memberIds: string[];
  // Its people, for who may post; whether the reader sets its rules, and
  // whether they look after the workspace.
  people: Choice[];
  manages: boolean;
  admin: boolean;
  // Whether the organization has several workspaces (Slack's Grid).
  grid: boolean;
  onRename: () => void;
  onArchived: () => void;
  onPrivate: () => void;
  // The add people window, where people of other organizations are invited.
  onAddPeople: () => void;
}) {
  const { t, channel } = props;
  // A guest renames, closes and archives no channel, a frontline member
  // neither, nor brings another organization in (guest.ts).
  const guest = useGuest();
  const frontline = useFrontline();
  const changes = !guest && !frontline;
  const [asking, setAsking] = useState(false);
  const [askingPrivate, setAskingPrivate] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [sharing, setSharing] = useState(false);
  const rules = useChannelRules(channel.id);
  // Copying the members' names, said for a moment when it copied.
  const copied = useCopied();
  const [failed, setFailed] = useState("");
  const remove = async () => {
    setDeleting(false);
    const answer = await callMethod("admin.conversations.delete", { channel_id: channel.id });
    if (answer.ok) props.onArchived();
    else setFailed(whyWords(t, answer.error));
  };
  // An archived channel's tab, as Slack's: bringing it back (a frozen copy never comes back), and deleting it.
  if (channel.is_archived) {
    return (
      <>
        <div className="m-card m-settings-list">
          {changes && !channel.is_frozen && (
            <button type="button" className="m-settings-row" onClick={() => void act("conversations.unarchive", { channel: channel.id }).then((went) => went && props.onPrivate())}>
              <I.Archive size={18} />
              {t("unarchiveThis")}
            </button>
          )}
          {props.admin && (
            <button type="button" className="m-settings-row m-danger-link" onClick={() => setDeleting(true)}>
              <I.Trash size={18} />
              {t("deleteChannel")}
            </button>
          )}
        </div>
        {deleting && <DeleteChannel t={t} onClose={() => setDeleting(false)} onArchive={() => setDeleting(false)} onYes={() => void remove()} />}
        {failed && <p className="m-field-error" role="alert">{failed}</p>}
      </>
    );
  }
  return (
    <>
      <div className="m-card">
        <div className="m-card-row">
          <div>
            <strong>{t("channelNameCard")}</strong>
            <p># {channel.name}</p>
          </div>
          {changes && <button type="button" className="m-link-button" onClick={props.onRename}>{t("edit")}</button>}
        </div>
      </div>
      {/* Slack's card for working with other organizations, as it shows on a channel shared with none (and open). */}
      {changes && !channel.is_general && !channel.is_archived && !channel.connected_team_ids?.length && !channel.conversation_host_id && (
        <div className="m-card">
          <div className="m-card-row">
            <div>
              <strong>{t("adminConnect")}</strong>
              <p>{t("connectCardHelp")}</p>
              <div className="m-card-buttons">
                <button type="button" className="m-plain m-small" onClick={props.onAddPeople}><I.PersonPlus size={14} /> {t("addPeople")}</button>
                <button type="button" className="m-plain m-small" onClick={() => setSharing(true)}><I.LinkIcon size={14} /> {t("shareLink")}</button>
              </div>
            </div>
          </div>
        </div>
      )}
      {/* Read again once one is removed, as after making it private. */}
      <ChannelOrganizations t={t} channel={channel} admin={props.admin} workspace={props.workspace} onRemoved={props.onPrivate} />
      <ChannelPermissions t={t} channel={channel.id} rules={rules} manages={props.manages} people={props.people} archived={channel.is_archived} guests={props.grid ? channel.name : undefined} />
      <ChannelHabits t={t} channel={channel} rules={rules} manages={props.manages} />
      <MessageHistory t={t} channel={channel.id} />
      <div className="m-card m-settings-list">
        <button type="button" className="m-settings-row" onClick={() => void copied.copy("names", props.memberNames.join(", "))}>
          {t("copyMemberNames")}
          {copied.said === "names" && <span className="m-copied-note">{t("copied")}</span>}
        </button>
        <CopyEmails t={t} ids={props.memberIds} copied={copied} />

        {!channel.is_general && !channel.is_private && changes && (
          <button type="button" className="m-settings-row" onClick={() => setAskingPrivate(true)}>
            <I.Lock size={18} />
            {t("makePrivate")}
          </button>
        )}
        {!channel.is_general && changes && (
          <button type="button" className="m-settings-row m-danger-link" onClick={() => setAsking(true)}>
            <I.Archive size={18} />
            {t("archiveForEveryone")}
          </button>
        )}
        {!channel.is_general && props.admin && (
          <button type="button" className="m-settings-row m-danger-link" onClick={() => setDeleting(true)}>
            <I.Trash size={18} />
            {t("deleteChannel")}
          </button>
        )}
      </div>
      {sharing && <ShareLinkWindow t={t} channel={channel} onClose={() => setSharing(false)} />}
      {deleting && (
        <DeleteChannel
          t={t}
          onClose={() => setDeleting(false)}
          onArchive={() => (setDeleting(false), setAsking(true))}
          onYes={() => void remove()}
        />
      )}
      {failed && <p className="m-field-error" role="alert">{failed}</p>}
      {askingPrivate && (
        <Confirm
          t={t}
          title={t("makePrivateTitle")}
          yes={t("makePrivateYes")}
          danger
          onClose={() => setAskingPrivate(false)}
          onYes={async () => {
            setAskingPrivate(false);
            const answer = await callMethod("admin.conversations.convertToPrivate", { channel_id: channel.id });
            if (answer.ok) props.onPrivate();
            else setFailed(whyWords(t, answer.error));
          }}
        >
          <div className="m-confirm-body">
            <p>{t("makePrivateHelp", { channel: channel.name })}</p>
            <ul>
              <li>{t("makePrivateHelp1")}</li>
              <li>{t("makePrivateHelp2", { workspace: props.workspace })}</li>
            </ul>
          </div>
        </Confirm>
      )}
      {asking && (
        <Confirm
          t={t}
          title={t("archiveTitle")}
          yes={t("archiveYes")}
          danger
          onClose={() => setAsking(false)}
          onYes={async () => {
            setAsking(false);
            const answer = await callMethod("conversations.archive", { channel: channel.id });
            if (answer.ok) props.onArchived();
            else setFailed(whyWords(t, answer.error));
          }}
        >
          <div className="m-confirm-body">
            <p>{t("archiveHelp1")}</p>
            <ul>
              <li>{t("archiveHelp2")}</li>
              <li>{t("archiveHelp3")}</li>
              <li>{t("archiveHelp4")}</li>
            </ul>
            <p>{t("archiveHelp5")}</p>
          </div>
        </Confirm>
      )}
    </>
  );
}
