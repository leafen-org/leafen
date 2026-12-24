// The sharing window's settings: whether editors may share (in My Drive; a
// shared drive's items follow its setting), who may download, copy and print
// — writers too, or only readers — and a folder's limited access. With
// several items open each setting is set on all of them, and shows a dash
// where they don't agree; with a folder among them there are only those a
// folder has too, limiting its access left for its own window.
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { type DriveFile } from "../api";
import { t } from "../i18n";
import { Icon } from "../icons";
import { Check, ShareWindow } from "./parts";
import { isFolder } from "./sharing";
import { guideUrl } from "../shell/guide";

type Patch = (file: DriveFile) => Record<string, unknown>;

const writersKept = (file: DriveFile) => file.downloadRestrictions?.itemDownloadRestriction?.restrictedForWriters === true;

export function ShareSettings({ files, busy, onBack, onChange }: { files: DriveFile[]; busy: boolean; onBack: () => void; onChange: (patch: Patch, said: string) => Promise<void> }) {
  const single = files.length === 1 ? files[0] : null;
  const mine = files.filter((file) => !file.driveId);
  const folders = files.some(isFolder);
  const plain = folders ? [] : files;
  const inDrive = files.every((file) => file.driveId);
  const mayChange = plain.every((file) => file.capabilities?.canChangeItemDownloadRestriction !== false);
  const of = (items: DriveFile[], on: (file: DriveFile) => boolean) => ({ checked: items.every(on), mixed: items.some(on) && !items.every(on) });
  const copying = (patch: Patch, who: "Writers" | "Owners" | "Everyone") => void onChange(patch, t(`share.copySaid${who}`));
  const editors = of(plain, (file) => !writersKept(file));
  const sharing = of(mine, (file) => file.writersCanShare !== false);
  return (
    <ShareWindow title={single ? t("share.settingsTitle", { name: fileNameInLine(single.name) }) : t("share.settingsTitleMany", { count: files.length })} onBack={onBack} busy={busy}>
      <div className="share-settings">
        {(mine.length > 0 || (folders && !single)) && <h3>{t("share.settingsAccess")}</h3>}
        {mine.length > 0 && (
          <>
            <Check
              {...sharing} held={busy} label={t("share.editorsCanShare")} more={{ label: t("share.editorsLearnMore"), href: guideUrl("sharing") }}
              onChange={(on) => void onChange((file) => (file.driveId ? {} : { writersCanShare: on }), t(on ? "share.editorsShareSaid" : "share.editorsKeptSaid"))}
            />
            {/* Editors of a folder it is in, or is put in later, can still share that folder. */}
            {!sharing.checked && !sharing.mixed && (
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
              onChange={(on) => copying(() => ({ downloadRestrictions: { itemDownloadRestriction: { restrictedForWriters: !on } } }), on ? "Writers" : "Owners")}
            />
            <Check
              {...of(plain, (file) => !writersKept(file) && !file.copyRequiresWriterPermission)} disabled={!mayChange || !editors.checked} held={busy} label={t("share.copyViewers")}
              onChange={(on) => copying(() => ({ copyRequiresWriterPermission: !on }), on ? "Everyone" : "Writers")}
            />
          </>
        )}
        {single && isFolder(single) && single.parents?.length ? (
          <Check
            checked={single.inheritedPermissionsDisabled === true} label={t("share.limit", { name: fileNameInLine(single.name) })} hint={t("share.limitBody")} more={{ label: t("share.learnMore"), href: guideUrl("sharing") }}
            onChange={(on) => void onChange(() => ({ inheritedPermissionsDisabled: on }), t("share.limitChanged", { name: fileNameInLine(single.name) }))}
          />
        ) : folders && !single ? (
          <div data-tip={t("share.limitOneOnly")}>
            <Check checked={false} disabled label={t("share.limitSeveral")} more={{ label: t("share.learnMore"), href: guideUrl("sharing") }} onChange={() => undefined} />
          </div>
        ) : null}
      </div>
    </ShareWindow>
  );
}
