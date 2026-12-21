// The sharing window's settings: whether editors may share (in My Drive; a
// shared drive's items follow its setting), who may download, copy and print
// — writers too, or only readers — and a folder's limited access. With
// several items open each setting is set on all of them, and shows a dash
// where they don't agree.
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { type DriveFile } from "../api";
import { t } from "../i18n";
import { Icon } from "../icons";
import { Check, ShareWindow } from "./parts";
import { isFolder } from "./sharing";
import { guideUrl } from "../shell/guide";
import { useDrive } from "../state";

type Patch = (file: DriveFile) => Record<string, unknown>;

const writersKept = (file: DriveFile) => file.downloadRestrictions?.itemDownloadRestriction?.restrictedForWriters === true;

export function ShareSettings({ files, busy, onBack, onChange }: { files: DriveFile[]; busy: boolean; onBack: () => void; onChange: (patch: Patch, said: string) => Promise<void> }) {
  const { about } = useDrive();
  const single = files.length === 1 ? files[0] : null;
  const mine = files.filter((file) => !file.driveId);
  const plain = files.filter((file) => !isFolder(file));
  const inDrive = files.every((file) => file.driveId);
  const mayChange = plain.every((file) => file.capabilities?.canChangeItemDownloadRestriction !== false);
  const of = (items: DriveFile[], on: (file: DriveFile) => boolean) => ({ checked: items.every(on), mixed: items.some(on) && !items.every(on) });
  const copying = (patch: Patch, who: "Writers" | "Owners" | "Everyone") => void onChange(patch, t(`share.copySaid${who}`));
  const editors = of(plain, (file) => !writersKept(file));
  const sharing = of(mine, (file) => file.writersCanShare !== false);
  // As the original's: with editors kept from sharing, those of a folder it is in can still share that folder.
  const inFolder = mine.some((file) => file.parents?.some((parent) => parent !== about.rootFolderId));
  return (
    <ShareWindow title={single ? t("share.settingsTitle", { name: fileNameInLine(single.name) }) : t("share.settingsTitleMany", { count: files.length })} onBack={onBack} busy={busy}>
      <div className="share-settings">
        {mine.length > 0 && (
          <>
            <h3>{t("share.settingsAccess")}</h3>
            {/* The original tells nothing of this change: its box says it. */}
            <Check {...sharing} held={busy} label={t("share.editorsCanShare")} more={{ label: t("share.editorsLearnMore"), href: guideUrl("sharing") }} onChange={(on) => void onChange((file) => (file.driveId ? {} : { writersCanShare: on }), "")} />
            {!sharing.checked && !sharing.mixed && inFolder && (
              <div className="share-note">
                <Icon name="info" size={20} /> {t("share.parentEditors")}
              </div>
            )}
          </>
        )}
        {plain.length > 0 && (
          <>
            <h3>{t("share.copyGroup")}</h3>
            <Check
              {...editors} disabled={!mayChange} held={busy} label={t(inDrive ? "share.copyContributors" : "share.copyEditors")}
              onChange={(on) => copying((file) => (isFolder(file) ? {} : { downloadRestrictions: { itemDownloadRestriction: { restrictedForWriters: !on } } }), on ? "Writers" : "Owners")}
            />
            <Check
              {...of(plain, (file) => !writersKept(file) && !file.copyRequiresWriterPermission)} disabled={!mayChange || !editors.checked} held={busy} label={t("share.copyViewers")}
              onChange={(on) => copying((file) => (isFolder(file) ? {} : { copyRequiresWriterPermission: !on }), on ? "Everyone" : "Writers")}
            />
          </>
        )}
        {single && isFolder(single) && single.parents?.length ? (
          <Check
            checked={single.inheritedPermissionsDisabled === true} label={t("share.limit", { name: fileNameInLine(single.name) })} hint={t("share.limitBody")} more={{ label: t("share.learnMore"), href: guideUrl("sharing") }}
            onChange={(on) => void onChange(() => ({ inheritedPermissionsDisabled: on }), t("share.limitChanged", { name: fileNameInLine(single.name) }))}
          />
        ) : null}
      </div>
    </ShareWindow>
  );
}
