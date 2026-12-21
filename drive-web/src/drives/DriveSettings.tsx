// A shared drive's settings, behind its members window's gear or opened on
// their own: who outside the organization and outside the drive may reach
// its files, whether content managers share folders, and who may download,
// copy and print. A manager changes them unless the administrator keeps them.
import { useState } from "react";
import type { RestrictionsChange, SharedDrive } from "../api";
import { t } from "../i18n";
import { Icon } from "../icons";
import { useOrganization } from "../share/GeneralAccess";
import { Check, ShareWindow } from "../share/parts";
import { useDrive } from "../state";

export function DriveSettings({ drive, onBack, onChange }: { drive: SharedDrive; onBack?: () => void; onChange: (patch: RestrictionsChange, said: string) => Promise<void> }) {
  const { closeDialog } = useDrive();
  const organization = useOrganization();
  const r = drive.restrictions;
  const locked = !drive.capabilities.canChangeDriveMembersOnlyRestriction;
  const writers = r.downloadRestriction?.restrictedForWriters === true;
  // Saving, as the original's: a bar along the top, the boxes held and Done saying it saves.
  const [busy, setBusy] = useState(false);
  const set = (patch: RestrictionsChange, said: string) => (setBusy(true), void onChange(patch, said).finally(() => setBusy(false)));
  return (
    <ShareWindow
      title={t("drives.settingsTitle")} onBack={onBack} help={!onBack} busy={busy}
      foot={
        onBack ? undefined : (
          <>
            <span className="grow" />
            <button className="share-pill filled" disabled={busy} onClick={closeDialog}>
              {t(busy ? "drives.saving" : "drives.done")}
            </button>
          </>
        )
      }
    >
      <div className="share-settings drive-settings">
        <h3>{t("drives.access")}</h3>
        <Check checked={!r.domainUsersOnly} disabled={locked} held={busy} label={t("drives.outside", { organization })} onChange={(on) => set({ domainUsersOnly: !on }, t(on ? "drives.outsideOn" : "drives.outsideOff", { organization }))} />
        <Check checked={!r.driveMembersOnly} disabled={locked} held={busy} label={t("drives.nonMembers")} onChange={(on) => set({ driveMembersOnly: !on }, t(on ? "drives.nonMembersOn" : "drives.nonMembersOff"))} />
        <h3>{t("drives.rolePermissions")}</h3>
        <Check
          checked={!r.sharingFoldersRequiresOrganizerPermission} disabled={locked} held={busy} label={t("drives.managersShareFolders")}
          onChange={(on) => set({ sharingFoldersRequiresOrganizerPermission: !on }, t(on ? "drives.shareFoldersOn" : "drives.shareFoldersOff"))}
        />
        <h3>{t("drives.copyWho")}</h3>
        <Check
          checked={!writers} disabled={locked} held={busy} label={t("drives.copyContributors")}
          // Taken from its contributors, it is taken from its viewers too: the original names all four when they could.
          onChange={(on) =>
            set({ downloadRestriction: { restrictedForWriters: !on } }, t(on ? "drives.copyWritersOn" : r.copyRequiresWriterPermission ? "drives.copyWritersOff" : "drives.copyAllOff"))}
        />
        <Check
          checked={!writers && !r.copyRequiresWriterPermission} disabled={locked || writers} held={busy} label={t("drives.copyViewers")}
          onChange={(on) => set({ copyRequiresWriterPermission: !on }, t(on ? "drives.copyReadersOn" : "drives.copyReadersOff"))}
        />
        {/* Who may change them, under them, as the original says it to everyone else. */}
        {locked && (
          <div className="share-note drive-settings-note">
            <Icon name="info" size={20} />
            <span>{t(r.adminManagedRestrictions ? "drives.adminManaged" : "drives.managersOnly")}</span>
          </div>
        )}
      </div>
    </ShareWindow>
  );
}
