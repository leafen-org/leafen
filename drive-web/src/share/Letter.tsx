// A letter to the people an item is shared with, or to a shared drive's
// members: whom by their roles, a subject and a message, mailed by the
// server in the sender's name.
import { useMemo, useState } from "react";
import { ApiError, type Permission } from "../api";
import { t } from "../i18n";
import { useDrive } from "../state";
import { Check, Field, MessageField, nameOf, ShareWindow } from "./parts";
import { keyOf, PeopleField, type Chip } from "./PeopleField";
import { driveRoles, roleName } from "./roles";
import { sharingApi } from "./sharingApi";
import { listed } from "../i18n/joined";

/** Says whom a letter couldn't go to, when that is why it was refused. */
export function notSentLine(error: unknown): string | null {
  return error instanceof ApiError && error.about.length ? t("share.notSent", { who: listed(error.about) }) : null;
}

function chipFor(perm: Permission): Chip {
  const { name } = nameOf(perm);
  if (perm.type === "group") return { key: `group:${perm.id}`, name, groupId: perm.id, known: true };
  return { key: (perm.emailAddress || perm.id).toLowerCase(), name, address: perm.emailAddress, userId: perm.id, known: true };
}

export function LetterPage({ item, people, title, inDrive = false, onBack }: {
  item: { id: string; name: string }; people: Permission[] | null; title: string; inDrive?: boolean; onBack?: () => void;
}) {
  const { closeDialog, notify, fail, about } = useDrive();
  const others = useMemo(() => {
    return (people ?? []).filter((perm) => (perm.type === "user" || perm.type === "group") && perm.id !== about.user.permissionId);
  }, [people, about.user.permissionId]);
  const held = [...driveRoles, "owner"].reverse().filter((role) => others.some((perm) => perm.role === role));
  const of = (role: string) => others.filter((perm) => perm.role === role).map(chipFor);
  const [chips, setChips] = useState<Chip[]>(() => others.map(chipFor));
  // The people may come after the window (LetterFor.tsx): all of them are in it then, with whoever was picked meanwhile.
  const [known, setKnown] = useState(people !== null);
  if (!known && people) (setKnown(true), setChips([...others.map(chipFor), ...chips.filter((chip) => !others.some((perm) => chipFor(perm).key === chip.key))]));
  const [copy, setCopy] = useState(false);
  const [subject, setSubject] = useState(item.name);
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const has = (chip: Chip) => chips.some((each) => each.key === chip.key);
  const send = async () => {
    setBusy(true);
    setError("");
    try {
      const { notSent } = await sharingApi.write(item.id, { to: chips.filter((chip) => !chip.groupId).map(keyOf), groupIds: chips.flatMap((chip) => chip.groupId ?? []), subject, message, copyToMe: copy });
      closeDialog();
      notify(notSent.length ? t("share.notSent", { who: listed(notSent) }) : t("share.letterSent"));
    } catch (refused) {
      const line = notSentLine(refused);
      if (!line) fail(refused);
      setError(line ?? "");
      setBusy(false);
    }
  };
  return (
    <ShareWindow
      title={title} onBack={onBack} busy={!people}
      foot={
        <>
          <button className="text-button" onClick={onBack ?? closeDialog}>
            {t("share.cancel")}
          </button>
          <button className="share-pill filled" disabled={busy || !chips.length || !subject.trim()} onClick={() => void send()}>
            {t("share.send")}
          </button>
        </>
      }
    >
      <div className="letter-roles">
        {held.map((role) => {
          const all = of(role);
          const on = all.filter(has).length;
          return (
            <Check
              key={role} checked={on === all.length} mixed={on > 0 && on < all.length} label={t("share.roleCount", { role: roleName(role, inDrive), count: all.length })}
              onChange={(wanted) => setChips([...chips.filter((chip) => !all.some((each) => each.key === chip.key)), ...(wanted ? all : [])])}
            />
          );
        })}
        <Check checked={copy} label={t("share.copyToMe")} onChange={setCopy} />
      </div>
      <PeopleField label={t("share.letterTo")} chips={chips} onChips={setChips} focus={people !== null && !others.length} />
      <Field label={t("share.subject")} filled={Boolean(subject)}>
        <input aria-label={t("share.subject")} value={subject} onChange={(event) => setSubject(event.target.value)} />
      </Field>
      <MessageField value={message} onChange={setMessage} />
      {error && <p className="error-text" role="alert">{error}</p>}
    </ShareWindow>
  );
}
