// The admin console, at /drive/ac/…: Drive and Office's own organization — its
// people, groups and units, and what they find of each other — and Drive and
// Office itself: whom it is on for, its settings, storage, the shared drives,
// ownership transfer, data restore and the log of what administrators did here.
// It runs these services alone: accounts, sign-in, SSO and every other service
// are the server's own administration's, and the documents and the messenger
// have their own. It is the server administrator's alone.
import { Fragment, useEffect, useState } from "react";
import { serverAdminFromHere, useServerAdministrator } from "@leafen/shared-web/serverAdministrator";
import { t, type MessageKey } from "../i18n";
import { Icon, type IconName } from "../icons";
import { go } from "../router";
import { useDrive } from "../state";
import "./admin.css";
import { AdminLog } from "./AdminLog";
import { AudienceDetail, Audiences } from "./Audiences";
import { ConsoleSearch } from "./ConsoleSearch";
import { DriveLog } from "./DriveLog";
import { GroupDetail, Groups } from "./Groups";
import { Guests } from "./Guests";
import { Classification } from "./labels/Classification";
import { LabelEditor } from "./labels/LabelEditor";
import { LabelList } from "./labels/LabelList";
import { MigrationPage } from "./MigrationPage";
import { Migrations } from "./Migrations";
import { MigrationSteps } from "./MigrationSteps";
import type { ImportSource } from "../files/imports";
import { OrgUnits } from "./OrgUnits";
import { OutsideEditors } from "./OutsideEditors";
import { addressOf, ConsoleLink, type Step } from "./parts";
import { AlertCenter } from "./protection/AlertCenter";
import { Reports } from "./Reports";
import { Detectors } from "./protection/Detectors";
import { ProtectionRules } from "./protection/Protection";
import { RuleEditor } from "./protection/RuleEditor";
import { RulesLog } from "./protection/RulesLog";
import { apiControls, directorySections, sections, takeout } from "./schema";
import { SectionCards, type SectionCard } from "./SectionCards";
import { SettingsSection } from "./SettingsSection";
import { SharedDrivesAdmin } from "./SharedDrivesAdmin";
import type { Subject } from "./SideCard";
import { Storage, StorageSettings, StorageUsers } from "./Storage";
import { TransferOwnership } from "./TransferOwnership";
import { organizationOf, serviceOn, useAdminData, type AdminData, type ScreenProps } from "./useAdmin";
import { TrustRules } from "./trust/TrustRules";
import { UserDetail } from "./UserDetail";
import { Users } from "./Users";
import { MatterDetail, Matters } from "./vault/Matters";
import { Retention } from "./vault/Retention";

/**
 * A place in the menu; one with places under it opens and closes, one of them at a time, and so does one of those with
 * its own. `holds` are the other paths it is the place of; `server` names the item of the server's management page it
 * leads to instead (serverAdminFromHere), shown to the server's administrator alone.
 */
type Place = { path: string; label: MessageKey; icon?: IconName; under?: Place[]; holds?: string[]; server?: string };

const menu: Place[] = [
  { path: "", label: "admin.nav.home", icon: "home" },
  {
    path: "directory", label: "admin.nav.directory", icon: "people", under: [
      { path: "users", label: "admin.users" }, { path: "groups", label: "admin.groups" },
      { path: "targetaudiences", label: "admin.audiences.title" }, { path: "guests", label: "admin.guests" }, { path: "orgunits", label: "admin.units" },
      { path: "directorysettings", label: "admin.nav.directorySettings" },
    ],
  },
  {
    path: "apps", label: "admin.nav.apps", icon: "grid", under: [
      { path: "managedsettings", label: "admin.nav.driveDocs", holds: ["list/shareddrives", "drive/transferownership"] },
    ],
  },
  { path: "security", label: "admin.nav.security", icon: "shield", under: [
    { path: "dataprotection", label: "dlp.title" }, { path: "trust", label: "trust.title" }, { path: "dc/labels", label: "admin.labels.manager" },
    { path: "dc/classification", label: "admin.classification.title" }, { path: "alertcenter", label: "dlp.alertCenter" },
    { path: "reports", label: "admin.reports.title" },
    { path: "security/apicontrols", label: "admin.apps.title" },
  ] },
  { path: "vault", label: "vault.title", icon: "lock", under: [{ path: "retention", label: "vault.retention" }, { path: "matters", label: "vault.matters" }] },
  { path: "storage", label: "admin.section.storage", icon: "cloud" },
  // Taking all the organization's data out is the server's backups: the server's administrator's, on its management page.
  { path: "data", label: "admin.nav.data", icon: "move", under: [{ path: "data/importexport", label: "admin.nav.importExport", under: [
    { path: "data/migration", label: "migration.title" }, { path: "data/export", label: "admin.nav.dataExport", server: "backups" },
    { path: "data/mydriveexport", label: "admin.takeout.title", holds: ["data/takeout"] },
  ] }] },
  { path: "reporting", label: "admin.nav.reporting", icon: "list", under: [
    { path: "reporting/audit/drive", label: "admin.driveLog.title" }, { path: "reporting/audit/rules", label: "dlp.log.title" }, { path: "reporting/audit/admin", label: "admin.log.title" },
  ] },
];

const isAt = (place: Place, section: string): boolean =>
  [place.path, ...(place.holds ?? [])].some((path) => section === path || (path !== "" && section.startsWith(`${path}/`)));

/** Whether a place, or one under it, is where the console is. */
const holdsAt = (place: Place, section: string): boolean => place.under ? place.under.some((each) => holdsAt(each, section)) : isAt(place, section);

const narrow = () => window.matchMedia("(max-width: 900px)").matches;

export function AdminConsole({ section }: { section: string }) {
  const { about } = useDrive();
  useEffect(() => {
    document.title = `${t("admin.title")} — Leafen`;
  }, []);
  // Nothing of the organization is asked for someone who doesn't run it.
  if (!about.leafenOrganization?.administrator) {
    return (
      <main className="center-page">
        <p>{t("admin.notAdministrator")}</p>
        <a className="pill-button primary" href="/drive/my-drive">{t("admin.backToDrive")}</a>
      </main>
    );
  }
  return <Console section={section} />;
}

function Console({ section: address }: { section: string }) {
  const { notify } = useDrive();
  // The server's own lines — its management page and its accounts — are its administrator's alone.
  const serverAdmin = useServerAdministrator();
  const [data, problem, reload, again] = useAdminData();
  const [opened, setOpened] = useState<string | null>(null);
  const [inner, setInner] = useState<string | null>(null);
  const section = address.split("/").map(decodeURIComponent).join("/");
  // A label being edited has the window to itself, with no menu of the console's beside it.
  const editingLabel = section.startsWith("dc/labels/");
  // On a narrow screen the menu stands above the page, so it is away until asked for; and while a label is edited.
  const [folded, setFolded] = useState(() => narrow() || editingLabel);
  const holding = menu.find((place) => place.under && holdsAt(place, section));
  const holdingInner = holding?.under?.find((each) => each.under && holdsAt(each, section))?.path;
  useEffect(() => {
    if (holding) setOpened(holding.path);
    if (holdingInner) setInner(holdingInner);
  }, [holding, holdingInner]);
  useEffect(() => {
    if (narrow()) setFolded(true);
  }, [section]);
  // Gone into a label's editor the menu goes away, and comes back as it is left.
  useEffect(() => {
    if (!narrow()) setFolded(editingLabel);
  }, [editingLabel]);
  if (problem?.shut)
    return (
      <main className="center-page">
        <p>{problem.said}</p>
        <button className="pill-button primary" onClick={again}>{t("admin.reauth.again")}</button>
        <a className="text-button" href="/drive/my-drive">{t("admin.backToDrive")}</a>
      </main>
    );
  if (problem) return <main className="center-page">{t("toast.failed", { message: problem.said })}</main>;
  if (!data) return <main className="center-page muted">{t("app.loading")}</main>;
  const open = (path: string) => go(addressOf(path));
  return (
    <div className={`ac-frame${folded ? " folded" : ""}`}>
      <header className="ac-head">
        <button className="icon-button" aria-label={t("admin.menu")} aria-expanded={!folded} onClick={() => setFolded(!folded)}><Icon name="menu" /></button>
        <span className="ac-brand">{t("admin.title")}</span>
        <span className="ac-organization">{organizationOf(data)}</span>
        <ConsoleSearch data={data} open={open} />
        <a className="pill-button" href="/drive/my-drive">{t("admin.backToDrive")}</a>
      </header>
      <nav className="ac-nav" aria-label={t("admin.title")}>
        {menu.map((place) => <MenuPlace key={place.path} place={place} section={section} opened={opened === place.path} turn={() => setOpened(opened === place.path ? null : place.path)}
          inner={inner} turnInner={(path) => setInner(inner === path ? null : path)} serverAdmin={serverAdmin} />)}
        {serverAdmin && (
          <>
            <span className="ac-nav-line" />
            {/* Top lines of the menu as the others: the arrow's place first, so the icon and words start where theirs do. */}
            <a className="ac-nav-item" href={serverAdminFromHere()}><span className="ac-nav-turn" /><Icon name="admin" /><span className="grow">{t("gear.serverAdmin")}</span></a>
            <a className="ac-nav-item" href="/server/users"><span className="ac-nav-turn" /><Icon name="open" /><span className="grow">{t("admin.nav.accounts")}</span></a>
          </>
        )}
      </nav>
      <main className="ac-main">
        <Body section={section} data={data} reload={reload} notify={notify} open={open} />
      </main>
    </div>
  );
}

function MenuPlace({ place, section, opened, turn, inner, turnInner, serverAdmin }: {
  place: Place; section: string; opened: boolean; turn: () => void; inner: string | null; turnInner: (path: string) => void; serverAdmin: boolean;
}) {
  const here = Boolean(place.under?.some((each) => holdsAt(each, section)));
  const leaf = (each: Place, depth: string) => each.server
    ? serverAdmin && <a key={each.path} className={`ac-nav-item ${depth}`} href={serverAdminFromHere(each.server)}>{t(each.label)}</a>
    : <ConsoleLink key={each.path} path={each.path} className={`ac-nav-item ${depth}${isAt(each, section) ? " current" : ""}`}>{t(each.label)}</ConsoleLink>;
  if (!place.under) {
    return <ConsoleLink path={place.path} className={`ac-nav-item${isAt(place, section) ? " current" : ""}`}><span className="ac-nav-turn" />{place.icon && <Icon name={place.icon} />}{t(place.label)}</ConsoleLink>;
  }
  return (
    <>
      <button className={`ac-nav-item${here && !opened ? " current" : ""}`} aria-expanded={opened} onClick={turn}>
        <span className="ac-nav-turn"><Icon name={opened ? "down" : "right"} size={14} /></span>
        {place.icon && <Icon name={place.icon} />}
        {t(place.label)}
      </button>
      {opened && place.under.map((each) => !each.under ? leaf(each, "under") : (
        <Fragment key={each.path}>
          <button className={`ac-nav-item under holder${holdsAt(each, section) && inner !== each.path ? " current" : ""}`} aria-expanded={inner === each.path}
            onClick={() => turnInner(each.path)}>
            <span className="ac-nav-turn"><Icon name={inner === each.path ? "down" : "right"} size={14} /></span>
            {t(each.label)}
          </button>
          {inner === each.path && each.under.map((deeper) => leaf(deeper, "under deeper"))}
        </Fragment>
      ))}
    </>
  );
}

/** The services whose settings have pages of their own: what each is called, where it is, and the way there. */
const driveAndOffice = () => ({ subject: { name: t("admin.nav.driveDocs"), icon: "drive" } satisfies Subject, path: "managedsettings", steps: [{ name: t("admin.nav.apps") }] satisfies Step[] });
const directory = () => ({ subject: { name: t("admin.nav.directorySettings"), icon: "people" } satisfies Subject, path: "directorysettings", steps: [] satisfies Step[] });

function Body({ section, ...props }: ScreenProps & { section: string }) {
  const under = (place: string) => (section.startsWith(`${place}/`) ? section.slice(place.length + 1) : "");
  if (under("users")) return <UserDetail key={under("users")} {...props} id={under("users")} />;
  if (under("groups")) return <GroupDetail key={under("groups")} {...props} id={under("groups")} />;
  if (under("targetaudiences")) return <AudienceDetail key={under("targetaudiences")} {...props} id={under("targetaudiences")} />;
  if (under("dataprotection/rules")) return <RuleEditor key={under("dataprotection/rules")} {...props} id={under("dataprotection/rules")} />;
  const [label, part] = under("dc/labels").split("/");
  if (label) return <LabelEditor key={label} {...props} id={label} rules={part === "rules"} />;
  if (under("matters")) return <MatterDetail key={under("matters")} {...props} id={under("matters")} />;
  // A source's page of steps: "new" alone is the first source's.
  const [made, source] = under("data/migration").split("/");
  if (made === "new") return <MigrationSteps key={source} {...props} source={(["googleDrive", "dropbox", "oneDrive", "sharePoint"].includes(source) ? source : "googleDrive") as ImportSource} />;
  if (under("data/migration")) return <MigrationPage key={under("data/migration")} {...props} id={under("data/migration")} />;
  const named = sections.find((each) => each.id === under("managedsettings"));
  if (named) return <SettingsSection key={named.id} {...props} section={named} place={driveAndOffice()} />;
  const about = directorySections.find((each) => each.id === under("directorysettings"));
  if (about) return <SettingsSection key={about.id} {...props} section={about} place={directory()} />;
  switch (section) {
    case "users":
      return <Users {...props} />;
    case "groups":
      return <Groups {...props} />;
    case "guests":
      return <Guests {...props} />;
    case "targetaudiences":
      return <Audiences {...props} />;
    case "orgunits":
      return <OrgUnits {...props} />;
    case "directorysettings":
      return <SectionCards subject={directory().subject} steps={[{ name: t("admin.nav.directorySettings") }]}
        cards={directorySections.map((each) => ({ path: `directorysettings/${each.id}`, title: t(each.title), body: t(each.body) }))} />;
    case "managedsettings":
      return <DriveAndOffice data={props.data} />;
    case "managedsettings/outsideeditors":
      return <OutsideEditors {...props} />;
    case "list/shareddrives":
      return <SharedDrivesAdmin {...props} />;
    case "drive/transferownership":
      return <TransferOwnership {...props} />;
    case "dc/classification":
      return <Classification {...props} />;
    case "dc/labels":
      return <LabelList {...props} />;
    case "reporting/audit/admin":
      return <AdminLog {...props} />;
    case "reporting/audit/drive":
      return <DriveLog {...props} />;
    case "reporting/audit/rules":
      return <RulesLog {...props} />;
    case "dataprotection":
      return <ProtectionRules {...props} />;
    case "dataprotection/detectors":
      return <Detectors {...props} />;
    case "trust":
      return <TrustRules {...props} />;
    case "retention":
      return <Retention {...props} />;
    case "matters":
      return <Matters {...props} />;
    case "alertcenter":
      return <AlertCenter {...props} />;
    case "reports":
      return <Reports {...props} />;
    case "storage":
      return <Storage {...props} />;
    case "storage/users":
      return <StorageUsers {...props} />;
    case "data/migration":
      return <Migrations {...props} />;
    case "storage/settings":
      return <StorageSettings {...props} />;
    case "security/apicontrols":
      return <SettingsSection {...props} section={apiControls} place={{ subject: { name: t("admin.apps.title"), icon: "shield" }, path: "security/apicontrols", steps: [{ name: t("admin.nav.security") }] }} />;
    case "data/mydriveexport":
    // The address it had before.
    case "data/takeout":
      return <SettingsSection {...props} section={takeout} place={{ subject: { name: t("admin.takeout.title"), icon: "move" }, path: "data/mydriveexport", steps: [{ name: t("admin.nav.data") }, { name: t("admin.nav.importExport") }] }} />;
    default:
      return <Home data={props.data} />;
  }
}

function Home({ data }: { data: AdminData }) {
  const cards: { path: string; title: MessageKey; body: string }[] = [
    { path: "users", title: "admin.users", body: t("admin.home.people", { count: data.overview.users }) },
    { path: "groups", title: "admin.groups", body: t("admin.home.groups", { count: data.overview.groups }) },
    { path: "orgunits", title: "admin.units", body: t("admin.home.units", { count: data.units.length }) },
    { path: "managedsettings", title: "admin.nav.driveDocs", body: t("admin.home.driveDocs") },
    { path: "list/shareddrives", title: "admin.sharedDrives", body: t("admin.home.drives", { count: data.drives.filter((drive) => drive.status === "ACTIVE").length }) },
    { path: "dc/labels", title: "admin.labels.manager", body: t("admin.labels.about") },
    { path: "dc/classification", title: "admin.classification.title", body: t("admin.classification.about") },
    { path: "storage", title: "admin.section.storage", body: t("admin.home.storage") },
  ];
  return (
    <div className="ac-page">
      <div className="ac-cards">
        {cards.map((card) => (
          <ConsoleLink key={card.path} path={card.path} className="ac-box ac-home">
            <span className="ac-section-title">{t(card.title)}</span>
            <span className="muted">{card.body}</span>
          </ConsoleLink>
        ))}
      </div>
    </div>
  );
}

/** Drive and Office's sections in their order, its shared drives and ownership transfer among them. */
function DriveAndOffice({ data }: { data: AdminData }) {
  const on = { all: "admin.service.stateOn", none: "admin.service.stateOff", some: "admin.service.stateSome" } as const;
  const state = <span className={serviceOn(data) === "none" ? "" : "ac-good"}>{t(on[serviceOn(data)])}</span>;
  const card = (id: string): SectionCard[] => sections.filter((section) => section.id === id).map((section) => ({ path: `managedsettings/${id}`, title: t(section.title), body: t(section.body) }));
  const cards: SectionCard[] = [
    ...card("service").map((each) => ({ ...each, body: "", state })), ...card("sharing"), ...card("approvals"), ...card("migrationsettings"),
    { path: "list/shareddrives", title: t("admin.sharedDrives"), body: t("admin.home.drivesBody") },
    { path: "drive/transferownership", title: t("admin.transfer.title"), body: t("admin.transfer.rowBody") },
    ...card("features"), ...card("templates"), ...card("activitydashboard"),
    { path: "managedsettings/outsideeditors", title: t("admin.outside.title"), body: t("admin.outside.rowBody") },
    ...card("esignature"), ...card("filerestoration"),
  ];
  return <SectionCards subject={driveAndOffice().subject} steps={[...driveAndOffice().steps, { name: t("admin.nav.driveDocs") }]} cards={cards}
    side={<p className="ac-side-state"><span className="muted">{t("admin.drive.status")}</span><br />{state}</p>} />;
}
