// What a matter exported: each a download of the files as they were and a
// list of them, for fifteen days.
import { useCallback, useEffect, useState } from "react";
import { saveFrom } from "../../api";
import { formatWhen } from "../../format";
import { formatNumber, t } from "../../i18n";
import { Icon } from "../../icons";
import { failed, shownBytes, type Notify } from "../useAdmin";
import { vaultApi, type Matter, type VaultExport } from "./vaultApi";

export function Exports({ matter, notify }: { matter: Matter; notify: Notify }) {
  const [list, setList] = useState<VaultExport[] | null>(null);
  const load = useCallback(() => void vaultApi.exports(matter.matterId).then(setList, failed(notify)), [matter.matterId]);
  useEffect(load, [load]);
  const download = (made: VaultExport) => void vaultApi.downloadExport(matter.matterId, made.id).then((address) => saveFrom(address), failed(notify));
  return (
    <>
      <p className="ac-hint"><Icon name="info" size={18} />{t("vault.exportsAbout")}</p>
      <table className="ac-table">
        <thead><tr><th>{t("admin.thingName")}</th><th className="number">{t("vault.files")}</th><th className="number">{t("vault.size")}</th><th>{t("admin.drive.creator")}</th><th>{t("admin.drive.created")}</th><th>{t("vault.expires")}</th><th /></tr></thead>
        <tbody>
          {list?.length === 0 && <tr><td colSpan={7} className="muted">{t("vault.noExports")}</td></tr>}
          {list?.map((made) => (
            <tr key={made.id} className={made.status === "EXPIRED" ? "muted" : ""}>
              <td>{made.name}</td><td className="number">{formatNumber(Number(made.stats.exportedArtifactCount))}</td><td className="number">{shownBytes(Number(made.stats.sizeInBytes))}</td><td>{made.requester.email}</td>
              <td>{formatWhen(made.createTime)}</td><td>{made.status === "EXPIRED" ? t("vault.expired") : formatWhen(made.expireTime)}</td>
              <td className="ac-row-acts">
                {made.status === "COMPLETED" && <button className="text-button" onClick={() => download(made)}>{t("vault.download")}</button>}
                <button className="icon-button small" aria-label={t("admin.delete")} onClick={() => void vaultApi.removeExport(matter.matterId, made.id).then(load, failed(notify))}><Icon name="trash" size={18} /></button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </>
  );
}
