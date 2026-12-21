// General access: whom an item's link opens it to, and with what role —
// changed at once. With several items open, one row changes it on all of
// them, and each has its own under it.
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { api, ApiError, type DriveFile, type Permission } from "../api";
import { eachItem } from "../files/each";
import { shownKind } from "../format";
import { t } from "../i18n";
import { Icon, KindIcon } from "../icons";
import { useDrive } from "../state";
import { PickButton, type Pick } from "./parts";
import { roleName, roleRank, roles, roleVerb } from "./roles";
import type { Ask } from "./ShareDialog";
import { fromAbove, isFolder, isOwn, leastRole, type Access } from "./sharing";
import { sharingApi, type General, type Scope } from "./sharingApi";

/** Whom an item's link opens it to: no one, the organization or a target audience of it by its domain, or anyone. */
export type Target = { scope: Scope; domain?: string };

/** The permission an item's link opens it by: anyone's, or the organization's. */
export const generalOf = (perms: Permission[]) => perms.find((perm) => perm.type === "anyone") ?? perms.find((perm) => perm.type === "domain");
const targetOf = (perm?: Permission): Target => (perm ? { scope: perm.type as Scope, domain: perm.type === "domain" ? perm.domain : undefined } : { scope: "restricted" });
const isSame = (one: Target | null, other: Target) => one?.scope === other.scope && one.domain === other.domain;

/** The drive's organization by the name its administrators gave it. */
export function useOrganization(): string {
  return useDrive().about.leafenOrganization?.name || t("share.organizationDefault");
}

/** An audience's name: the whole organization's is the organization's own. */
export const audienceName = (audience: { name: string; everyone?: boolean }, organization: string) => (audience.everyone || !audience.name ? organization : audience.name);

/** Whom a permission to a domain opens an item to, by name. */
export const openedTo = (perm: { displayName?: string; deleted?: boolean }, organization: string) => (perm.deleted ? t("share.audienceGone") : perm.displayName || organization);

/** Sets an item's general access, its own: what a folder above gives stays. */
export async function setGeneral(file: DriveFile, perms: Permission[], target: Target, role: Permission["role"], asked = false) {
  const own = perms.filter((perm) => (perm.type === "anyone" || perm.type === "domain") && isOwn(perm));
  const same = own.find((perm) => isSame(targetOf(perm), target));
  if (same) await api.changePermission(file.id, same.id, { role });
  // Opened first: one that is refused, or asked about, leaves what there was.
  else if (target.scope !== "restricted") await api.share(file.id, { type: target.scope, role, domain: target.domain }, { leafenWarnOutside: !asked || undefined });
  for (const perm of own) if (perm !== same) await api.unshare(file.id, perm.id);
}

/** That viewers see comments too, where a file's link opens it to more than those named. */
export function ViewersNote({ files, access }: { files: DriveFile[]; access: Access | null }) {
  if (!files.some((file) => !isFolder(file) && generalOf(access?.get(file.id) ?? []))) return null;
  return (
    <div className="share-note">
      <Icon name="info" size={20} /> {t(files.length > 1 ? "share.viewersSeeSome" : "share.viewersSee")}
    </div>
  );
}

export function GeneralAccess({ files, access, busy, onNow, onAsk }: {
  files: DriveFile[]; access: Access | null; busy: boolean; onNow: (work: () => Promise<unknown>, said?: string) => Promise<void>; onAsk: (ask: Ask) => void;
}) {
  const { fail } = useDrive();
  const organization = useOrganization();
  const allowed = useAllowed(files);
  if (!access) return null;
  const all = (items: DriveFile[], work: (file: DriveFile, perms: Permission[]) => Promise<void>) =>
    onNow(async () => {
      const { failed } = await eachItem(items, (file) => work(file, access.get(file.id) ?? []));
      if (failed.length) throw failed[0].error;
    });
  /** Opens some items to someone, asked about first where a data protection rule warns of it for what they hold. */
  const openTo = (items: DriveFile[], target: Target) =>
    onNow(async () => {
      const set = (asked: boolean) => (file: DriveFile) => {
        const perms = access.get(file.id) ?? [];
        return setGeneral(file, perms, target, generalOf(perms)?.role ?? "reader", asked);
      };
      const { failed } = await eachItem(items, set(false));
      const warned = failed.filter(({ error }) => error instanceof ApiError && error.reason === "sensitiveContentWarning").map(({ item }) => item);
      if (warned.length < failed.length) throw failed.find(({ item }) => !warned.includes(item))!.error;
      if (warned.length) {
        onAsk({ title: t("share.sensitiveTitle"), body: t("share.sensitiveLink"), yes: t("share.outsideYes"), run: async () => {
          const again = await eachItem(warned, set(true));
          if (again.failed.length) throw again.failed[0].error;
        } });
      }
    });
  /** Whom all of some items may be opened to, with what they are opened to now. */
  const targets = (items: DriveFile[], now?: Permission): (Target & { name: string })[] => {
    const every = (may: (general: Partial<General>) => boolean) => items.every((file) => may(allowed.get(file.id) ?? {}));
    const offered = (allowed.get(items[0].id)?.targetAudiences ?? []).filter(({ domain }) => every((general) => Boolean(general.targetAudiences?.some((each) => each.domain === domain))));
    const audiences = offered.map((each) => ({ scope: "domain" as Scope, domain: each.domain, name: audienceName(each, organization) }));
    const kept = now?.type === "domain" && !audiences.some((each) => each.domain === now.domain) ? [{ ...targetOf(now), name: openedTo(now, organization) }] : [];
    const anyone = now?.type === "anyone" || every((general) => Boolean(general.scopes?.includes("anyone")));
    return [{ scope: "restricted", name: t("share.restricted") }, ...audiences, ...kept, ...(anyone ? [{ scope: "anyone" as Scope, name: t("share.anyone") }] : [])];
  };
  const scopePicks = (items: DriveFile[], now: Target | null): Pick[] =>
    targets(items, items.length === 1 ? generalOf(access.get(items[0].id) ?? []) : undefined).flatMap((target, at, every): Pick[] => {
      const pick: Pick = {
        label: target.name, choice: true, checked: isSame(now, target),
        onPick: () => {
          if (isSame(now, target)) return;
          // What a folder above opens is closed on that folder.
          const perm = items.length === 1 ? generalOf(access.get(items[0].id) ?? []) : undefined;
          const folder = target.scope === "restricted" && perm && !isOwn(perm) ? fromAbove(perm) : undefined;
          if (folder && perm) {
            return void api.get(folder).then(
              (parent) => onAsk({ title: t("share.removeParentTitle"), body: t("share.removeParentGeneral", { folder: fileNameInLine(parent.name) }), yes: t("share.removeParent"), run: () => api.unshare(folder, perm.id) }),
              fail,
            );
          }
          void openTo(items, target);
        },
      };
      return at > 0 && every[at - 1].scope !== target.scope ? ["separator", pick] : [pick];
    });
  const rolePicks = (items: DriveFile[], now: string | null): Pick[] => [
    { heading: t(items.length > 1 ? "share.roleForAll" : "share.role") },
    ...roles.map((role): Pick => ({
      label: roleName(role), hint: role === "writer" && items.some(isFolder) ? t("share.role.writerFolder") : undefined, choice: true, checked: now === role,
      disabled: items.every((file) => roleRank(role) < Math.max(0, ...(access.get(file.id) ?? []).filter((perm) => perm.type === generalOf(access.get(file.id) ?? [])?.type).map(leastRole))),
      onPick: () => void (now !== role && all(items, async (file, perms) => {
        const general = generalOf(perms);
        if (general) await setGeneral(file, perms, targetOf(general), role);
      })),
    })),
  ];
  const row = (file: DriveFile) => {
    const general = generalOf(access.get(file.id) ?? []);
    const target = targetOf(general);
    const { scope } = target;
    return (
      <div className="share-row general">
        <span className={`general-mark ${scope}`} aria-hidden>
          <Icon name={scope === "anyone" ? "globe" : scope === "domain" ? "building" : "lock"} size={18} filled={scope === "domain"} />
        </span>
        <span className="share-names">
          <PickButton
            start className="inline" menuClass="picks-access" picks={scopePicks([file], target)} disabled={busy} name={t("share.general")}
            label={general?.type === "domain" ? openedTo(general, organization) : t(scope === "anyone" ? "share.anyone" : "share.restricted")}
          />
          <span className="share-under">
            {scope === "restricted" ? t("share.restrictedBody") : t(scope === "anyone" ? "share.anyoneBody" : "share.organizationBody", { role: roleVerb(general?.role ?? "reader") })}
          </span>
        </span>
        {general && <PickButton label={roleName(general.role)} picks={rolePicks([file], general.role)} disabled={busy} name={t("share.role")} />}
      </div>
    );
  };
  const each = files.map((file) => generalOf(access.get(file.id) ?? []));
  const open = files.filter((_, index) => each[index]);
  const now = each.every((perm) => isSame(targetOf(perm), targetOf(each[0]))) ? targetOf(each[0]) : null;
  const opened = each.filter((perm) => perm !== undefined);
  const role = opened.length && opened.every((perm) => perm.role === opened[0].role) ? opened[0].role : null;
  return (
    <section className="share-general">
      <div className="share-section">
        <h3>{t("share.general")}</h3>
      </div>
      {files.length === 1 ? (
        row(files[0])
      ) : (
        <>
          <div className="share-row all">
            <PickButton start className="inline" menuClass="picks-access" label={targets(files, each[0]).find((target) => isSame(now, target))?.name ?? t("share.mixedScopes")}
              picks={[{ heading: t("share.scopeForAll") }, ...scopePicks(files, now)]} disabled={busy} name={t("share.general")} />
            <span className="grow" />
            {open.length > 0 && <PickButton label={role ? roleName(role) : t("share.mixedRoles")} picks={rolePicks(open, role)} disabled={busy} name={t("share.role")} />}
          </div>
          {/* As the original's: the last picked first, in a room of their own that scrolls. */}
          <EachRoom>
            {[...files].reverse().map((file) => (
              <div key={file.id} className="share-each">
                <FileChip file={file} />
                {row(file)}
              </div>
            ))}
          </EachRoom>
        </>
      )}
    </section>
  );
}

/** What each item may be opened to, by what its shared drive and the organization's settings let. */
function useAllowed(files: DriveFile[]): Map<string, Partial<General>> {
  const [allowed, setAllowed] = useState<Map<string, Partial<General>>>(new Map());
  const ids = files.map((file) => file.id).join(" ");
  useEffect(() => {
    let live = true;
    const each = ids.split(" ").map((id) => sharingApi.beside(id).then((answer) => [id, answer.leafenGeneral ?? {}] as const));
    Promise.all(each).then((read) => live && setAllowed(new Map(read)), () => undefined);
    return () => {
      live = false;
    };
  }, [ids]);
  return allowed;
}

/** The items' own rows, 110 high at most, a line above while some are scrolled past and below while more are under. */
function EachRoom({ children }: { children: ReactNode }) {
  const room = useRef<HTMLDivElement>(null);
  const [edges, setEdges] = useState("");
  const read = () => {
    const box = room.current;
    if (!box) return;
    const said = `${box.scrollTop > 0 ? " above" : ""}${box.scrollTop + box.clientHeight < box.scrollHeight - 1 ? " below" : ""}`;
    setEdges((was) => (was === said ? was : said));
  };
  useLayoutEffect(read);
  return (
    <div ref={room} className={`share-eachs${edges}`} onScroll={read}>
      {children}
    </div>
  );
}

/** An item named in a window, with its kind. */
export function FileChip({ file }: { file: DriveFile }) {
  return (
    <span className="file-chip">
      <KindIcon kind={shownKind(file)} color={file.folderColorRgb} shared={file.shared} size={18} />
      <span>{file.name}</span>
    </span>
  );
}
