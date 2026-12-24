import { menuParted, type MenuLine } from "@/lib/menuOrder";
import { fileNameInLine } from "../../../../shared-web/src/fileNames";
import type { ReactNode, RefObject } from "react";
import { useTranslation } from "react-i18next";
import { ArrowUpRightIcon, DownloadCircleIcon, Pencil, Trash } from "@/icons/leafen";
import type { FileAttachment } from "@/lib/types";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { PhoneSheetMenu, PhoneSheetRow } from "@/components/shell/PhoneSheet";
import { SidebarActionMenu } from "@/components/sidebar/SidebarActionMenu";

type TileRow = { key: string; line: MenuLine; label: string; icon: ReactNode; separatorBefore?: boolean; choose(): void };

/**
 * A files card tile's "⋯" menu: 원본 보기, 다운로드, 이름 바꾸기 and 삭제 with their marks,
 * a linked file downloading too — on a desktop a 200px menu hanging from the
 * "⋯"'s foot at its start, its first row lit; on a touch screen a white list
 * at the screen's foot with no head (PhoneSheetMenu). A choice closes it
 * first. The files list keeps its own menu (PropertyFileActionMenu).
 */
export function PropertyFileTileMenu({ file, button, close, downloadOne, openOriginal, startRename, removeFile }: {
  file: FileAttachment;
  button: RefObject<HTMLButtonElement | null>;
  close(): void;
  downloadOne(file: FileAttachment): Promise<void>;
  openOriginal(file: FileAttachment): Promise<void>;
  startRename(file: FileAttachment): void;
  removeFile(id: string): void;
}) {
  const { t } = useTranslation(["propertyCell", "common"]);
  const { touch } = useSidebarLayout(true);
  const label = t("propertyCell:fileActions", { name: fileNameInLine(file.name) });
  const rows = menuParted<TileRow>("row", [
    { key: "open", line: "view-original", label: t("propertyCell:viewOriginal"), icon: <ArrowUpRightIcon size="regular" aria-hidden="true" />, choose: () => void openOriginal(file) },
    { key: "download", line: "download", label: t("propertyCell:download"), icon: <DownloadCircleIcon size="regular" aria-hidden="true" />, choose: () => void downloadOne(file) },
    { key: "rename", line: "rename", label: t("propertyCell:rename"), icon: <Pencil size="regular" aria-hidden="true" />, choose: () => startRename(file) },
    { key: "delete", line: "delete", label: t("common:actions.delete"), icon: <Trash size="regular" aria-hidden="true" />, choose: () => removeFile(file.id) },
  ], (row) => row.line, (row, separatorBefore) => ({ ...row, separatorBefore }));
  if (touch) return (
    <PhoneSheetMenu label={label} onClose={close}>
      {rows.map((row) => <PhoneSheetRow key={row.key} icon={row.icon} label={row.label} more={false}
        onPress={() => { close(); row.choose(); }} data={{ "data-file-tile-action": row.key }} />)}
    </PhoneSheetMenu>
  );
  return (
    <SidebarActionMenu button={button} label={label} width={200} gap={0} highlightFirst close={close} data={{ "data-file-tile-menu": "" }}
      rows={rows.map((row) => ({ key: row.key, label: row.label, icon: row.icon, separatorBefore: row.separatorBefore, data: { "data-file-tile-action": row.key },
        run: () => { close(); row.choose(); } }))} />
  );
}
