// What a screen reader hears of a list row's cells, as the original's names
// them: whose it is, when it was last changed and by whom, how large it is
// and what it takes of the storage — not the bare value — and the menu
// button by its keys.
import { SHORTCUT, type DriveFile } from "../api";
import { formatSize, formatWhen, ownerName } from "../format";
import { t } from "../i18n";
import { mac } from "../shell/keys";
import { tipWith } from "../shell/Tips";
import type { Column } from "./columns";

/** The keys that open an item's menu, as its button's tip and its name say. */
export const moreTip = () => tipWith(t("row.more"), mac ? "^A" : "⇧F10");

/** A cell's name where the original gives it one; none where its value says enough. */
export function cellSaid(column: Column, file: DriveFile): string | undefined {
  if (file.mimeType === SHORTCUT) return undefined;
  switch (column) {
    case "owner": {
      const name = ownerName(file);
      return name ? t("row.ownedBy", { name }) : undefined;
    }
    case "modified": {
      if (!file.modifiedTime) return undefined;
      const who = file.lastModifyingUser;
      const name = who ? (who.me ? t("owner.me") : who.displayName || who.emailAddress || "") : "";
      return name ? t("row.modifiedSaid", { when: formatWhen(file.modifiedTime), who: name }) : t("row.modifiedSaidAlone", { when: formatWhen(file.modifiedTime) });
    }
    case "size":
      return file.size === undefined
        ? t("row.sizeUnknown")
        : t("row.sizeSaid", { size: formatSize(file.size), used: formatSize(file.quotaBytesUsed ?? file.size) });
    default:
      return undefined;
  }
}
