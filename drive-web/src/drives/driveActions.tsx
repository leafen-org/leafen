// What can be done to a shared drive, from its row in the list and from the
// menu under its name: members, settings, theme, name, hiding, deleting.
import { useMemo } from "react";
import { api, FOLDER, type SharedDrive } from "../api";
import { Dialog, PromptDialog } from "../dialogs/Dialog";
import { oneKey, shownKey } from "../files/fileMenu";
import { t } from "../i18n";
import { DriveLabels } from "../labels/DriveLabels";
import { searchWithin } from "../files/searchQuery";
import { hasLabels } from "../labels/labelsApi";
import type { MenuItem } from "../Menu";
import { go } from "../router";
import { guideUrl } from "../shell/guide";
import { useDrive } from "../state";
import { LetterPage } from "../share/Letter";
import { Members } from "./Members";
import { PictureTheme } from "./PictureTheme";
import { ThemeGallery } from "./Themes";

export function useDriveActions() {
  const { notify, fail, openDialog, closeDialog, refresh, setDetailsOpen, setDetailsTab, setDetailsPart } = useDrive();
  return useMemo(() => {
    const actions = {
      create() {
        openDialog(
          <PromptDialog
            title={t("drives.new")}
            initial={t("drives.untitled")}
            narrow
            action={t("dialog.create")}
            onSubmit={async (name) => {
              const made = await api.createDrive(name);
              refresh();
              go(`/drive/folders/${made.id}`);
            }}
          />,
        );
      },
      members(drive: SharedDrive, page: "main" | "settings" = "main") {
        openDialog(<Members drive={drive} start={page} />);
      },
      rename(drive: SharedDrive) {
        openDialog(
          <PromptDialog
            title={t("drives.rename")}
            wide
            initial={drive.name}
            action={t("dialog.ok")}
            onSubmit={async (name) => {
              if (name === drive.name) return;
              await api.updateDrive(drive.id, { name });
              notify(t("drives.renamed"));
              refresh();
            }}
          />,
        );
      },
      themes(drive: SharedDrive) {
        openDialog(<ThemeGallery drive={drive} />);
      },
      /** Writes to a drive's members, those of each role picked together. */
      email(drive: SharedDrive) {
        void api.permissions(drive.id).then(
          ({ permissions }) => openDialog(<LetterPage inDrive item={drive} people={permissions.filter((perm) => !perm.pendingInvite)} title={t("drives.emailTitle", { name: drive.name })} />),
          fail,
        );
      },
      async hide(drive: SharedDrive, hidden: boolean) {
        try {
          await api.hideDrive(drive.id, hidden);
          refresh();
          notify(t(hidden ? "drives.hiddenToast" : "drives.unhiddenToast"), [
            { label: t("toast.undo"), run: () => void api.hideDrive(drive.id, !hidden).then(refresh, fail), redo: () => void actions.hide(drive, hidden) },
          ]);
        } catch (error) {
          fail(error);
        }
      },
      remove(drive: SharedDrive) {
        // As the original asks: 560 across, its gravest words in bold, a way to read more, and Delete a text button with the keyboard on it.
        openDialog(
          <Dialog
            wide="options"
            title={t("drives.deleteTitle")}
            actions={
              <>
                <button className="text-button" onClick={closeDialog}>
                  {t("dialog.cancel")}
                </button>
                <button
                  className="text-button"
                  autoFocus
                  onClick={() =>
                    void api.deleteDrive(drive.id).then(
                      () => {
                        closeDialog();
                        notify(t("drives.deleted", { name: drive.name }));
                        refresh();
                        go("/drive/shared-drives");
                      },
                      (error: unknown) => {
                        closeDialog();
                        fail(error);
                      },
                    )
                  }
                >
                  {t("drives.delete")}
                </button>
              </>
            }
          >
            <p className="dialog-text drive-delete-said">
              {t("drives.deleteBefore", { name: drive.name })}
              <strong>{t("drives.deleteStrong")}</strong>
              {t("drives.deleteAfter")}
              <a href={guideUrl("shared-drives")} target="_blank" rel="noreferrer">{t("share.learnMore")}</a>
            </p>
          </Dialog>,
        );
      },
      /** The menu of a shared drive, as the original's under its name and on its row. */
      menu(drive: SharedDrive): MenuItem[] {
        const can = drive.capabilities;
        const show = (tab: "details" | "activity", part?: "limits") => {
          go(`/drive/folders/${drive.id}`);
          setDetailsTab(tab);
          setDetailsPart(part ?? null);
          setDetailsOpen(true);
        };
        return [
          { label: t(can.canManageMembers ? "drives.manageMembers" : "drives.viewMembers"), icon: "people", onSelect: () => actions.members(drive) },
          { label: t("drives.emailMembers"), icon: "mail", onSelect: () => actions.email(drive) },
          { label: t("drives.settings"), icon: "settings", onSelect: () => actions.members(drive, "settings") },
          // A drive's labels are its managers' to manage, as the original greys them for everyone else.
          {
            label: t("drives.labels"), icon: "tune", disabled: !hasLabels() || !can.canManageMembers, tip: can.canManageMembers ? undefined : t("drives.labelsRefused"),
            onSelect: () => openDialog(<DriveLabels name={drive.name} />),
          },
          {
            label: t("drives.theme"),
            icon: "palette",
            disabled: !can.canChangeDriveBackground,
            tip: can.canChangeDriveBackground ? undefined : t("drives.themeRefused"),
            items: can.canChangeDriveBackground
              ? [
                  { label: t("drives.themeGallery"), icon: "grid", onSelect: () => actions.themes(drive) },
                  { label: t("drives.themeCustom"), icon: "upload", onSelect: () => openDialog(<PictureTheme drive={drive} />) },
                ]
              : undefined,
          },
          {
            label: t("drives.rename"), icon: "edit", shortcut: oneKey("⌥⌘E"), disabled: !can.canRenameDrive, tip: can.canRenameDrive ? undefined : t("drives.renameRefused"),
            onSelect: () => actions.rename(drive),
          },
          {
            label: t("drives.info"),
            icon: "info",
            items: [
              { label: t("drives.details"), icon: "info", shortcut: shownKey("⌘V D"), onSelect: () => show("details") },
              { label: t("drives.restrictions"), icon: "shield", onSelect: () => show("details", "limits") },
              { label: t("drives.activity"), icon: "activity", shortcut: shownKey("⌘V A"), onSelect: () => show("activity") },
              { label: t("drives.searchWithin", { name: drive.name }), icon: "search", onSelect: () => go(searchWithin(drive.id)) },
            ],
          },
          "separator",
          drive.hidden
            ? { label: t("drives.unhide"), icon: "eye", onSelect: () => void actions.hide(drive, false) }
            : { label: t("drives.hide"), icon: "eye", onSelect: () => void actions.hide(drive, true) },
          "separator",
          { label: t("drives.trash"), icon: "trash", onSelect: () => go(`/drive/trash/${drive.id}`) },
          {
            // A manager may delete only an empty drive; the others not at all — each told why, as the original.
            label: t("drives.delete"), icon: "close", disabled: !can.canDeleteDrive,
            tip: can.canDeleteDrive ? undefined : t(can.canManageMembers ? "drives.deleteNotEmpty" : "drives.deleteRefused"),
            onSelect: () => actions.remove(drive),
          },
        ];
      },
    };
    return actions;
  }, [notify, fail, openDialog, closeDialog, refresh, setDetailsOpen, setDetailsTab, setDetailsPart]);
}

/** A shared drive's top folder as an item, for the dialogs that take one. */
export function driveFolder(drive: SharedDrive) {
  return { id: drive.id, name: drive.name, mimeType: FOLDER, driveId: drive.id };
}
