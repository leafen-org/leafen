// General access: whom an item's link opens it to, and with what role —
// changed at once. With several items open, one row changes it on all of
// them, and each has its own under it; what the folders above any of them give
// stays there, asked about in one item's window alone.
import { useEffect, useLayoutEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { api, ApiError, type DriveFile, type Permission } from "../api";
import { eachItem } from "../files/each";
import { shownKind } from "../format";
import { t } from "../i18n";
import { Icon, KindIcon } from "../icons";
import { useDrive } from "../state";
import { PickButton, type Pick } from "./parts";
import { roleRank, rolesFor, rolesOn, roleVerb } from "./roles";
import type { Ask, Left } from "./ShareDialog";
import { changeOver, foldersOver, mayChangeOver, useFolders } from "./above";
import { isFolder, isOwn, leastRole, type Access } from "./sharing";
import { sharingApi, type General, type Scope } from "./sharingApi";

/** Whom an item's link opens it to: no one, the organization or a target audience of it by its domain, or anyone. */
export type Target = { scope: Scope; domain?: string };

/** The permission an item's link opens it by: anyone's, or the organization's. */
export const generalOf = (perms: Permission[]) => perms.find((perm) => perm.type === "anyone") ?? perms.find((perm) => perm.type === "domain");
/** What opens an item by its link, or to a search of the organization's. */
const linksIn = (perms: Permission[]) => perms.filter((perm) => perm.type === "anyone" || perm.type === "domain");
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

/**
 * Sets an item's general access, its own: what a folder above gives stays. `found`: whether those it is opened to find
 * it by a search too, or open it by its link alone, where that is changed.
 */
export async function setGeneral(file: DriveFile, perms: Permission[], target: Target, role: Permission["role"], asked = false, found?: boolean) {
  const own = linksIn(perms).filter(isOwn);
  const same = own.find((perm) => isSame(targetOf(perm), target));
  if (same && found === undefined) await api.changePermission(file.id, same.id, { role });
  // Opened first: one that is refused, or asked about, leaves what there was. Shared to the same audience again, it is theirs changed.
  else if (target.scope !== "restricted") {
    await api.share(file.id, { type: target.scope, role, domain: target.domain, ...(found === undefined ? {} : { allowFileDiscovery: found }) }, { leafenWarnOutside: !asked || undefined });
  }
  for (const perm of own) if (perm !== same) await api.unshare(file.id, perm.id);
}

/** Who may open an item by what it is opened to, and do what, as its row says under it: the organization's found by a search too. */
export function generalBody(general?: { type: string; role?: string; allowFileDiscovery?: boolean }): string {
  if (!general || general.type === "restricted") return t("share.restrictedBody");
  const role = roleVerb(general.role ?? "reader");
  if (general.type === "anyone") return t("share.anyoneBody", { role });
  return t(general.allowFileDiscovery ? "share.organizationFoundBody" : "share.organizationBody", { role });
}

/** That items differ, marked where a menu marks what they have: not to be picked. */
const mixed = (label: string): Pick => ({ label, choice: true, checked: true, disabled: true });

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
  files: DriveFile[]; access: Access | null; busy: boolean; onNow: (work: () => Promise<unknown>, said?: string, left?: Left) => Promise<void>; onAsk: (ask: Ask) => void;
}) {
  const { fail } = useDrive();
  const organization = useOrganization();
  const allowed = useAllowed(files);
  const above = useFolders(useMemo(() => files.flatMap((file) => linksIn(access?.get(file.id) ?? [])), [files, access]));
  if (!access) return null;
  const alone = files.length === 1;
  /** What is said once it is changed where some items are open by a link yet to someone it was to be closed to, or for more than was chosen. */
  const stays = (items: DriveFile[], more: (perm: Permission) => boolean): Left => (read) => {
    const over = items.flatMap((item) => linksIn(read.get(item.id) ?? []).filter(more));
    return over.length ? t(over.some((perm) => leastRole(perm) > 0) ? "share.linkStays" : "share.changedMeanwhile") : null;
  };
  const wider = (target: Target) => (perm: Permission) => target.scope !== "anyone" && !isSame(targetOf(perm), target);
  const higher = (role: string) => (perm: Permission) => roleRank(perm.role) > roleRank(role);
  /** What opens an item to more than those named, its own and the folders' above. */
  const linksOf = (item: DriveFile) => linksIn(access.get(item.id) ?? []);
  /** Has the folders above the item open it with less than they do, or not at all, asked about first with the folder named; else nothing of them is changed. */
  const askAbove = (item: DriveFile, to: Permission["role"] | null, then: () => Promise<unknown>) => {
    const links = to === null ? linksOf(item).filter((perm) => foldersOver(perm, to).length) : [generalOf(linksOf(item))!];
    const overs = links.map((perm) => ({ perm, over: foldersOver(perm, to).flatMap(({ folder, role }) => (folder ? [{ folder, role }] : [])) }));
    const [{ perm, over }] = overs;
    const named = (role: string, on: DriveFile) => (to !== null ? rolesOn([on]).named(role) : perm.type === "domain" ? openedTo(perm, organization) : t("share.anyone"));
    void api.oneOf(over[0].folder).then((folder) => onAsk({
      run: async () => {
        for (const each of overs) await changeOver(each.over.map((one) => one.folder), each.perm.id, to);
        await then();
      },
      left: stays([item], to === null ? wider({ scope: "restricted" }) : higher(to)),
      tree: { folder, item, was: [named(over[0].role, folder), named(perm.role, item)], to: to && rolesOn([item]).named(to), link: true },
    }), fail);
  };
  const all = (items: DriveFile[], work: (file: DriveFile, perms: Permission[]) => Promise<void>, left?: Left) =>
    onNow(async () => {
      const { failed } = await eachItem(items, (file) => work(file, access.get(file.id) ?? []));
      if (failed.length) throw failed[0].error;
    }, undefined, left);
  /** Opens some items to someone, asked about first where a data protection rule warns of it for what they hold. */
  const openTo = (items: DriveFile[], target: Target) =>
    onNow(async () => {
      const set = (asked: boolean) => (file: DriveFile) => {
        const perms = access.get(file.id) ?? [];
        const role = generalOf(perms)?.role ?? "reader";
        // Whoever has its link manages none of a shared drive's folder: they edit it.
        return setGeneral(file, perms, target, target.scope === "anyone" && role === "fileOrganizer" ? "writer" : role, asked);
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
      // Nothing is changed of those asked about yet.
      return warned.length === items.length ? "" : undefined;
    }, undefined, stays(items, wider(target)));
  /** Whom all of some items may be opened to, with what they are opened to now. */
  const targets = (items: DriveFile[], now?: Permission): (Target & { name: string })[] => {
    const every = (may: (general: Partial<General>) => boolean) => items.every((file) => may(allowed.get(file.id) ?? {}));
    const offered = (allowed.get(items[0].id)?.targetAudiences ?? []).filter(({ domain }) => every((general) => Boolean(general.targetAudiences?.some((each) => each.domain === domain))));
    const audiences = offered.map((each) => ({ scope: "domain" as Scope, domain: each.domain, name: audienceName(each, organization) }));
    const kept = now?.type === "domain" && !audiences.some((each) => each.domain === now.domain) ? [{ ...targetOf(now), name: openedTo(now, organization) }] : [];
    const anyone = now?.type === "anyone" || every((general) => Boolean(general.scopes?.includes("anyone")));
    // Nor closed where a folder above opens it that isn't the person's to share, or any of several's: closing their own would leave that.
    const closes = items.every((item) => linksOf(item).every((perm) => (alone ? mayChangeOver(perm, null, above) : !foldersOver(perm, null).length)));
    return [...(closes ? [{ scope: "restricted" as Scope, name: t("share.restricted") }] : []), ...audiences, ...kept, ...(anyone ? [{ scope: "anyone" as Scope, name: t("share.anyone") }] : [])];
  };
  const scopePicks = (items: DriveFile[], now: Target | null): Pick[] =>
    targets(items, items.length === 1 ? generalOf(access.get(items[0].id) ?? []) : undefined).flatMap((target, at, every): Pick[] => {
      const pick: Pick = {
        label: target.name, choice: true, checked: isSame(now, target),
        onPick: () => {
          if (isSame(now, target)) return;
          // What a folder above opens is closed on that folder.
          const [item] = items;
          if (target.scope === "restricted" && items.length === 1 && linksOf(item).some((perm) => foldersOver(perm, null).length)) {
            return askAbove(item, null, () => setGeneral(item, linksOf(item), target, "reader"));
          }
          void openTo(items, target);
        },
      };
      return at > 0 && every[at - 1].scope !== target.scope ? ["separator", pick] : [pick];
    });
  /**
   * The roles to give some items' link, what they have now marked, or that they differ; one item's own row offers too
   * whether those of the organization find it by a search.
   */
  const rolePicks = (items: DriveFile[], now: string | null, own?: Permission): Pick[] => [
    { heading: t(items.length > 1 ? "share.roleForAll" : "share.role") },
    ...(now === null ? [mixed(t("share.mixedRoles"))] : []),
    ...rolesFor(items, items.some((file) => generalOf(access.get(file.id) ?? [])?.type === "anyone")).map((role): Pick => ({
      label: rolesOn(items).named(role), hint: rolesOn(items).hint(role), choice: true, checked: now === role,
      disabled: items.some((file) => {
        const general = generalOf(linksOf(file));
        return general !== undefined && roleRank(role) < leastRole(general) && !(alone && mayChangeOver(general, role, above));
      }),
      why: t(alone ? "share.parentKeeps" : "share.severalKeep"),
      onPick: () => {
        const [item] = items, general = alone ? generalOf(linksOf(item)) : undefined;
        if (general && now !== role && foldersOver(general, role).length) {
          return askAbove(item, role, async () => isOwn(general) && setGeneral(item, linksOf(item), targetOf(general), role));
        }
        void (now !== role && all(items, async (file, perms) => {
          const general = generalOf(perms);
          if (general) await setGeneral(file, perms, targetOf(general), role);
        }, stays(items, higher(role))));
      },
    })),
    ...(own?.type === "domain" ? foundPicks(items[0], own) : []),
  ];
  const foundPicks = (file: DriveFile, perm: Permission): Pick[] => {
    const found = perm.allowFileDiscovery === true;
    const set = (to: boolean) => void (found !== to && all([file], (_, perms) => setGeneral(file, perms, targetOf(perm), perm.role, false, to)));
    const help = <span className="pick-help" data-tip={t("share.needLinkTip")} data-tip-place="above"><Icon name="help" size={20} /></span>;
    return [
      "separator",
      { heading: t("share.findable") },
      { label: t("share.findInSearch"), choice: true, checked: found, onPick: () => set(true) },
      { label: <span className="pick-with-help">{t("share.needLink")}{help}</span>, choice: true, checked: !found, onPick: () => set(false) },
    ];
  };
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
          <span className="share-under">{generalBody(general)}</span>
        </span>
        {general && <PickButton label={rolesOn([file]).named(general.role)} picks={rolePicks([file], general.role, general)} disabled={busy} name={t("share.role")} />}
      </div>
    );
  };
  const each = files.map((file) => generalOf(access.get(file.id) ?? []));
  const open = files.filter((_, index) => each[index]);
  // Found by a search or opened by the link alone, the organization is one audience or another.
  const found = (perm?: Permission) => perm?.allowFileDiscovery === true;
  const now = each.every((perm) => isSame(targetOf(perm), targetOf(each[0])) && found(perm) === found(each[0])) ? targetOf(each[0]) : null;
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
              picks={[{ heading: t("share.scopeForAll") }, ...(now ? [] : [mixed(t("share.mixedScopes")), "separator" as const]), ...scopePicks(files, now)]} disabled={busy} name={t("share.general")} />
            <span className="grow" />
            {open.length > 0 && <PickButton label={role ? rolesOn(open).named(role) : t("share.mixedRoles")} picks={rolePicks(open, role)} disabled={busy} name={t("share.role")} />}
          </div>
          {/* In a room of their own that scrolls. */}
          <EachRoom>
            {files.map((file) => (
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
export function EachRoom({ children }: { children: ReactNode }) {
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

/** An item named in a window, with its kind; `asked`: the one a question is about, a little larger and its name in a tip. */
export function FileChip({ file, asked = false }: { file: DriveFile; asked?: boolean }) {
  return (
    <span className="file-chip" data-tip={asked ? file.name : undefined}>
      <KindIcon kind={shownKind(file)} color={file.folderColorRgb} shared={file.shared} size={asked ? 20 : 18} />
      <span>{file.name}</span>
    </span>
  );
}
