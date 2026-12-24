// A shortcut's own part of the details, under those of the item it points to:
// why it doesn't open, where it doesn't, with what can be done about it, then
// the shortcut's facts and its own description.
import { useEffect, useState, type ReactNode } from "react";
import { api, type DriveFile } from "../api";
import { t, type MessageKey } from "../i18n";
import { Icon } from "../icons";
import { useDrive } from "../state";
import { useActions } from "./actions";
import { Part } from "./DetailParts";
import { ItemFacts } from "./ItemFacts";
import { brokenOf, type Broken } from "./shortcuts";
import { edited, fileEdits } from "./shown";

/** The item a shortcut points to: undefined while it is read, null where the person can't have it or it is gone. */
export function useTarget(shortcut: DriveFile | null): DriveFile | null | undefined {
  const { tick } = useDrive();
  const [read, setRead] = useState<{ of: string; target: DriveFile | null } | null>(null);
  const broken = shortcut && brokenOf(shortcut), of = shortcut?.shortcutDetails?.targetId;
  const reach = broken !== "NO_ACCESS" && broken !== "DELETED" ? of : undefined;
  useEffect(() => {
    if (!reach) return;
    let live = true;
    api.get(reach).then((target) => live && setRead({ of: reach, target }), () => live && setRead({ of: reach, target: null }));
    return () => {
      live = false;
    };
  }, [reach, tick]);
  // What is done to it here shows at once, as in the lists.
  useEffect(() => fileEdits.listen((edit) => setRead((now) => now?.target ? { ...now, target: edited(now.target, edit) } : now)), []);
  if (!reach) return null;
  return read?.of === reach ? read.target : undefined;
}

const words: Record<Broken, MessageKey> = { TRASHED: "shortcut.toTrashed", DELETED: "shortcut.toDeleted", NO_ACCESS: "shortcut.toNoAccess" };

/** That the shortcut doesn't open its item, to be put away for as long as its details are shown. */
function BrokenBand({ shortcut, broken }: { shortcut: DriveFile; broken: Broken }) {
  const actions = useActions();
  const [away, setAway] = useState(false);
  if (away) return null;
  return (
    <div className="shortcut-band" role="note">
      <Icon name={broken === "NO_ACCESS" ? "lock" : "trash"} size={20} />
      <p>{t(words[broken])}</p>
      <button className="icon-button small" aria-label={t("dialog.close")} onClick={() => setAway(true)}>
        <Icon name="close" size={18} />
      </button>
      <button className="text-button" onClick={() => (broken === "NO_ACCESS" ? actions.askForTarget(shortcut) : void actions.trash([shortcut]))}>
        {t(broken === "NO_ACCESS" ? "access.request" : "shortcut.delete")}
      </button>
    </div>
  );
}

/** `children`: the shortcut's own description. */
export function ShortcutPart({ shortcut, target, children }: { shortcut: DriveFile; target: DriveFile | null; children: ReactNode }) {
  const { detailsPart } = useDrive();
  const actions = useActions();
  const broken = brokenOf(shortcut);
  return (
    <Part icon="shortcut" title={t("details.shortcutDetails")} help={t("details.shortcutHelp")} start ask={detailsPart}>
      {broken && <BrokenBand key={`${shortcut.id} ${broken}`} shortcut={shortcut} broken={broken} />}
      <ItemFacts file={shortcut} original={target ? { name: target.name, open: () => actions.open(target) } : undefined} />
      {children}
    </Part>
  );
}
