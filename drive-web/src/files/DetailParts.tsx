// The parts of the details pane: who has access, what limits the person here
// and who set it so, and the item's or the shared drive's facts — the last two
// folding under their heads.
import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { api, FOLDER, type DriveFile, type Permission, type SharedDrive } from "../api";
import { useDriveActions } from "../drives/driveActions";
import { formatNumericDay, formatSize } from "../format";
import { language, sentences, t, type MessageKey } from "../i18n";
import { Icon, type IconName } from "../icons";
import { openedTo, useOrganization } from "../share/GeneralAccess";
import { Face, LearnMore, nameOf } from "../share/parts";
import { sharingApi, type Limit } from "../share/sharingApi";
import { useDrive } from "../state";
import { useActions } from "./actions";
import { broughtIntoSight } from "./broughtIntoSight";
import "./details.css";

/** The part the pane was opened for (state.tsx). */
type Ask = ReturnType<typeof useDrive>["detailsPart"];

/** A part that folds under its head; opened, and brought into sight, when the pane is opened for it, and folded for another. */
export function Part({ icon, title, help, name, start = false, ask, children }: {
  icon: IconName; title: string; /** What the part is of, in a tip by its title. */ help?: string; name?: NonNullable<Ask>["name"]; start?: boolean; ask: Ask; children: ReactNode;
}) {
  const [open, setOpen] = useState(ask ? ask.name === name : start);
  const section = useRef<HTMLElement>(null);
  useLayoutEffect(() => {
    if (!ask) return;
    setOpen(ask.name === name);
    return ask.name === name && section.current ? broughtIntoSight(section.current) : undefined;
  }, [ask, name]);
  return (
    <section className="detail-part" ref={section}>
      <button className="detail-head" aria-description={help} aria-expanded={open} onClick={() => setOpen(!open)}>
        <Icon name={icon} size={20} />
        <span className="grow">
          {title}
          {help && <span className="detail-help" data-tip={help}><Icon name="help" size={20} /></span>}
        </span>
        <Icon name={open ? "up" : "down"} size={18} />
      </button>
      {open && <div className="detail-inside">{children}</div>}
    </section>
  );
}

/** Who has access, as far as the person may see it, and the button to change it. */
export function AccessPart({ id, limited = false, onManage, label = t("details.manageAccess"), disabled = false, kept = false }: {
  id: string; limited?: boolean; onManage: () => void; label?: string; disabled?: boolean; /** Who has access isn't theirs to see. */ kept?: boolean;
}) {
  const { tick, about } = useDrive();
  const organization = useOrganization();
  const [access, setAccess] = useState<Permission[] | "kept" | null>(null);
  useEffect(() => {
    if (kept) return setAccess("kept");
    let live = true;
    setAccess(null);
    api.permissions(id).then((answer) => live && setAccess(answer.permissions), () => live && setAccess("kept"));
    return () => {
      live = false;
    };
  }, [id, tick, kept]);
  const held = access === "kept" || access === null ? [] : access;
  const people = held.filter((perm) => perm.type === "user" || perm.type === "group");
  const owner = people.find((perm) => perm.role === "owner");
  const others = people.filter((perm) => perm !== owner).map((perm) => nameOf(perm).name);
  const open = held.find((perm) => perm.type === "anyone") ?? held.find((perm) => perm.type === "domain");
  // Whose it is, then whom it is shared with; a shared drive's has no owner to name.
  const whose = !owner ? "" : owner.id === about.user.permissionId ? t("details.mine") : t("details.ownedBy", { owner: nameOf(owner).name });
  const names = new Intl.ListFormat(language(), { type: "conjunction" }).format(others.length > 3 ? others.slice(0, 2) : others);
  const shared = others.length > 3 ? t("details.sharedWithMore", { names, count: others.length - 2 }) : t(owner ? "details.wasShared" : "details.sharedWith", { names });
  const said = others.length ? sentences([whose, shared]) : open ? "" : t("details.private");
  return (
    <section className="detail-access">
      {limited && (
        <div className="detail-limited">
          <Icon name="limited" size={20} /> <span>{t("share.limitedBanner")} <LearnMore /></span>
        </div>
      )}
      <h3>{t("details.access")}</h3>
      {access === "kept" ? (
        <p className="detail-said">{t("details.accessKept")}</p>
      ) : (
        <>
          <div className="detail-faces">
            {people.slice(0, 6).map((perm) => {
              const { name } = nameOf(perm);
              return (
                <span key={perm.id} className={perm === owner && (others.length > 0 || open) ? "owner" : undefined} title={perm.id === about.user.permissionId ? t("share.you", { name }) : name}>
                  <Face name={name} group={perm.type === "group"} unknown={perm.pendingInvite} />
                </span>
              );
            })}
            {people.length > 6 && <span className="detail-more">+{people.length - 6}</span>}
            {open && (
              <span className={`general-mark ${open.type}`} title={open.type === "anyone" ? t("share.anyone") : openedTo(open, organization)}>
                <Icon name={open.type === "anyone" ? "globe" : "building"} size={18} filled={open.type === "domain"} />
              </span>
            )}
          </div>
          {said && <p className="detail-said">{said}</p>}
          {open && <p className="detail-said">{open.type === "anyone" ? t("details.openToAnyone") : t("details.openToOrganization", { organization: openedTo(open, organization) })}</p>}
        </>
      )}
      {/* Who may neither see it nor change it isn't offered it. */}
      {!(access === "kept" && disabled) && (
        <button className="outline-button detail-manage" disabled={disabled} onClick={onManage}>
          {label}
        </button>
      )}
    </section>
  );
}

const sources = { owner: "details.limitsOwner", drive: "details.limitsDrive", organization: "details.limitsOrganization" } as const;
const icons: Record<Limit["limits"][number], IconName> = { share: "share", copy: "copy", download: "download", print: "print", email: "mail" };

/** What the person can't do here, under who set it so. */
export function LimitsPart({ limits, ask }: { limits: Limit[] | null; ask: Ask }) {
  return (
    <Part icon="shield" title={t("drives.restrictions")} name="limits" ask={ask}>
      <LimitsBox limits={limits} />
    </Part>
  );
}

/** The limits alone, in the details' part and in a pane of their own (RestrictionsPane.tsx): that there are none in a box. */
export function LimitsBox({ limits }: { limits: Limit[] | null }) {
  return limits?.length === 0 ? <div className="limits-none"><LimitsList limits={limits} /></div> : <LimitsList limits={limits} />;
}

/** None, or each with who set it and what it stops. */
function LimitsList({ limits }: { limits: Limit[] | null }) {
  return (
    <>
      {limits === null ? (
        <p className="muted">{t("app.loading")}</p>
      ) : limits.length === 0 ? (
        <>
          <p className="limit-title">{t("details.noLimits")}</p>
          <p className="limit-body">{t("details.noLimitsBody")}</p>
        </>
      ) : (
        limits.map((limit) => (
          <div key={limit.source} className="limit">
            <p className="limit-title">{t(sources[limit.source])}</p>
            <p className="limit-body">{t(`${sources[limit.source]}Body` as MessageKey)}</p>
            <ul>
              {limit.limits.map((what) => (
                <li key={what}>
                  <span className={what === "share" ? "" : "limit-off"}>
                    <Icon name={icons[what]} size={20} />
                  </span>
                  {t(`details.limit.${what}` as MessageKey)}
                </li>
              ))}
            </ul>
          </div>
        ))
      )}
    </>
  );
}

/** What limits an item for the person, read when the item is shown. */
export function useLimits(id: string, version: string): Limit[] | null {
  const [limits, setLimits] = useState<Limit[] | null>(null);
  useEffect(() => {
    let live = true;
    sharingApi.beside(id).then((answer) => live && setLimits(answer.leafenLimits ?? []), () => live && setLimits([]));
    return () => {
      live = false;
    };
  }, [id, version]);
  return limits;
}

/** A shared drive's own details: its members, what limits the person there, and its facts. */
export function DriveDetails({ id }: { id: string }) {
  const { tick, fail, detailsPart } = useDrive();
  const actions = useDriveActions();
  const organization = useOrganization();
  const [drive, setDrive] = useState<SharedDrive | null>(null);
  useEffect(() => {
    let live = true;
    api.driveDetails(id).then((read) => live && setDrive(read), (error: unknown) => live && fail(error));
    return () => {
      live = false;
    };
  }, [id, tick, fail]);
  if (drive?.id !== id) return <p className="muted pad">{t("app.loading")}</p>;
  const creator = drive.leafenCreator;
  return (
    <div className="details-body parted">
      <div className="details-art">
        <Icon name="sharedDrive" size={80} filled />
      </div>
      {/* Manage access for every member — those who may not change who is in it see the members only. */}
      <AccessPart id={id} onManage={() => actions.members(drive)} />
      <LimitsPart limits={drive.leafenLimits ?? []} ask={detailsPart} />
      <Part icon="info" title={t("drives.factsTitle")} start ask={detailsPart}>
        <dl className="facts">
          <dt>{t("details.type")}</dt>
          <dd>{t("drives.kind")}</dd>
          <dt>{t("details.owner")}</dt>
          <dd>{organization}</dd>
          <dt>{t("drives.used")}</dt>
          <dd>{formatSize(drive.leafenStorageUsed ?? "0")}</dd>
          {creator && (
            <>
              <dt>{t("drives.creator")}</dt>
              <dd>{creator.me ? t("owner.me") : creator.displayName || creator.emailAddress}</dd>
            </>
          )}
          <dt>{t("details.created")}</dt>
          <dd>{formatNumericDay(drive.createdTime)}</dd>
        </dl>
      </Part>
    </div>
  );
}

/** An item's limits alone, where who has access isn't there to show. */
export function ItemLimits({ file }: { file: DriveFile }) {
  const { detailsPart, tick } = useDrive();
  return <LimitsPart limits={useLimits(file.id, `${file.version} ${tick}`)} ask={detailsPart} />;
}

/** An item's access and limits, between its picture and its facts. */
export function SharingParts({ file }: { file: DriveFile }) {
  const actions = useActions();
  return (
    <>
      <AccessPart id={file.id} limited={file.mimeType === FOLDER && file.inheritedPermissionsDisabled} disabled={file.capabilities?.canShare === false} onManage={() => actions.share(file)}
        kept={!!file.capabilities && !(["canShare", "canAddChildren", "canReadRevisions"] as const).some((may) => file.capabilities?.[may])} />
      <ItemLimits file={file} />
    </>
  );
}

