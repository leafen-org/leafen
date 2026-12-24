// What can be done to a shared drive, from its row in the list and from the
// menu under its name: members, settings, theme, name, hiding, deleting.
import { boldWords, sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { useMemo } from "react";
import { api, type SharedDrive } from "../api";
import { Dialog, PromptDialog } from "../dialogs/Dialog";
import { oneKey, shownKey } from "../files/fileMenu";
import { t } from "../i18n";
import { DriveLabels } from "../labels/DriveLabels";
import { searchWithin } from "../files/searchQuery";
import { labelsMayBe } from "../labels/labelsApi";
import type { MenuItem } from "../Menu";
import { menuInOrder } from "../menuOrder";
import { go } from "../router";
import { guideUrl } from "../shell/guide";
import { useDrive } from "../state";
import { LetterFor } from "../share/LetterFor";
import { hideDrive, knowDrives, shownDrives } from "./drivesShown";
import { DriveRename } from "./DriveRename";
import { Members } from "./Members";
import { PictureTheme } from "./PictureTheme";
import { ThemeGallery } from "./Themes";

export function useDriveActions() {
  const { notify, fail, openDialog, closeDialog, refresh, refreshAside, setDetailsOpen, setDetailsTab, setDetailsPart } = useDrive();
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
              // Its page heads with it as it opens.
              knowDrives([made]);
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
        openDialog(<DriveRename drive={drive} />);
      },
      themes(drive: SharedDrive) {
        openDialog(<ThemeGallery drive={drive} />);
      },
      /** Writes to a drive's members, those of each role picked together. */
      email(drive: SharedDrive) {
        openDialog(<LetterFor inDrive item={drive} title={t("drives.emailTitle", { name: drive.name })} />);
      },
      async hide(drive: SharedDrive, hidden: boolean) {
        try {
          await hideDrive(drive, hidden);
          notify(t(hidden ? "drives.hiddenToast" : "drives.unhiddenToast"), [
            { label: t("toast.undo"), run: () => void hideDrive({ ...drive, hidden }, !hidden).catch(fail).finally(refreshAside), redo: () => void actions.hide(drive, hidden) },
          ]);
        } catch (error) {
          fail(error);
        }
        refreshAside();
      },
      remove(drive: SharedDrive) {
        // The question is 560 across, its gravest words in bold, a way to read more, and Delete a text button with the keyboard on it.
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
                  onClick={(event) => {
                    // Deleted once the server says so: the button shows it was pressed meanwhile.
                    event.currentTarget.disabled = true;
                    void api.deleteDrive(drive.id).then(
                      () => {
                        shownDrives.gone(drive.id);
                        closeDialog();
                        notify(t("drives.deleted", { name: drive.name }));
                        refresh();
                        go("/drive/shared-drives");
                      },
                      (error: unknown) => {
                        closeDialog();
                        fail(error);
                      },
                    );
                  }}
                >
                  {t("drives.delete")}
                </button>
              </>
            }
          >
            <p className="dialog-text drive-delete-said">
              {sentencePlaces({ name: drive.name }, (at) => t("drives.deleteBody", at), boldWords)}
              <a href={guideUrl("shared-drives")} target="_blank" rel="noreferrer">{t("share.learnMore")}</a>
            </p>
          </Dialog>,
        );
      },
      /** The menu of a shared drive, under its name and on its row. */
      menu(drive: SharedDrive): MenuItem[] {
        const can = drive.capabilities;
        const show = (tab: "details" | "activity", part?: "limits") => {
          go(`/drive/folders/${drive.id}`);
          setDetailsTab(tab);
          setDetailsPart(part ?? null);
          setDetailsOpen(true);
        };
        return menuInOrder("drive", [
          ["members", { label: t(can.canManageMembers ? "drives.manageMembers" : "drives.viewMembers"), icon: "people", onSelect: () => actions.members(drive) }],
          ["email-members", { label: t("drives.emailMembers"), icon: "mail", onSelect: () => actions.email(drive) }],
          ["info", {
            label: t("drives.info"),
            icon: "info",
            items: [
              { label: t("drives.details"), icon: "info", shortcut: shownKey("⌘V D"), onSelect: () => show("details") },
              { label: t("drives.restrictions"), icon: "shield", onSelect: () => show("details", "limits") },
              { label: t("drives.activity"), icon: "activity", shortcut: shownKey("⌘V A"), onSelect: () => show("activity") },
              { label: t("drives.searchWithin", { name: drive.name }), icon: "search", onSelect: () => go(searchWithin(drive.id)) },
            ],
          }],
          ["drive-trash", { label: t("drives.trash"), icon: "trash", onSelect: () => go(`/drive/trash/${drive.id}`) }],
          ["theme", {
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
          }],
          ["rename", {
            label: t("drives.rename"), icon: "edit", shortcut: oneKey("⌥⌘E"), disabled: !can.canRenameDrive, tip: can.canRenameDrive ? undefined : t("drives.renameRefused"),
            onSelect: () => actions.rename(drive),
          }],
          // A drive's labels are its managers' to manage, greyed for everyone else.
          ["drive-labels", {
            label: t("drives.labels"), icon: "tune", disabled: !labelsMayBe() || !can.canManageMembers, tip: can.canManageMembers ? undefined : t("drives.labelsRefused"),
            onSelect: () => openDialog(<DriveLabels name={drive.name} />),
          }],
          ["drive-settings", { label: t("drives.settings"), icon: "settings", onSelect: () => actions.members(drive, "settings") }],
          ["hide-drive", drive.hidden
            ? { label: t("drives.unhide"), icon: "eye", onSelect: () => void actions.hide(drive, false) }
            : { label: t("drives.hide"), icon: "eye", onSelect: () => void actions.hide(drive, true) }],
          ["delete", {
            // A manager may delete only an empty drive; the others not at all — each told why.
            label: t("drives.delete"), icon: "close", disabled: !can.canDeleteDrive,
            tip: can.canDeleteDrive ? undefined : t(can.canManageMembers ? "drives.deleteNotEmpty" : "drives.deleteRefused"),
            onSelect: () => actions.remove(drive),
          }],
        ]);
      },
    };
    return actions;
  }, [notify, fail, openDialog, closeDialog, refresh, refreshAside, setDetailsOpen, setDetailsTab, setDetailsPart]);
}
