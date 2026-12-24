// The drive's icons. Each place has its icon by its name and size, and draws it
// from Leafen's one set (shared-web icons), as every service does; the drive's
// own are its kinds of file: a coloured tile with a letter, and a folder in its
// colour.
import {
  AddPersonIcon,
  AdminIcon,
  AppearanceIcon,
  AppsIcon,
  ArrowLeftIcon,
  ArrowDownIcon,
  ArrowRightIcon,
  BoldIcon,
  BulletListIcon,
  CalendarIcon,
  CaretDownIcon,
  CaretLeftIcon,
  CaretRightIcon,
  CaretUpIcon,
  CheckCircleIcon,
  CheckIcon,
  ChecklistIcon,
  ClockIcon,
  CloseIcon,
  CodeIcon,
  CommentIcon,
  ComputerIcon,
  DividerIcon,
  CopyIcon,
  DownloadIcon,
  DriveIcon,
  EditIcon,
  EnvelopeIcon,
  ExternalIcon,
  EyeIcon,
  FileIcon,
  FolderIcon,
  FolderUploadIcon,
  FullScreenIcon,
  GlobeIcon,
  GridIcon,
  HelpIcon,
  HistoryIcon,
  HomeIcon,
  InfoIcon,
  ItalicIcon,
  KeyboardIcon,
  LabelIcon,
  LimitedFolderIcon,
  LinkIcon,
  LockIcon,
  MenuIcon,
  MoreIcon,
  MoreVerticalIcon,
  MoveIcon,
  NewFolderIcon,
  NotHelpfulIcon,
  NotificationsIcon,
  NumberFieldIcon,
  OfflineIcon,
  OnDeviceIcon,
  OpenInNewIcon,
  PauseIcon,
  PeopleIcon,
  PersonIcon,
  PickOneIcon,
  PictureIcon,
  SidePaneIcon,
  PlayIcon,
  PlusIcon,
  PrintIcon,
  RefreshIcon,
  RobotIcon,
  SearchIcon,
  SearchOptionsIcon,
  SendIcon,
  SettingsIcon,
  SkipBackIcon,
  CaptionsIcon,
  RotateIcon,
  SharedDriveIcon,
  ShareHistoryIcon,
  ShieldIcon,
  ShortcutIcon,
  SortIcon,
  SpamIcon,
  SpeakerIcon,
  SpeakerOffIcon,
  StampIcon,
  StarIcon,
  StorageIcon,
  TextFieldIcon,
  TrashIcon,
  TrendIcon,
  UnderlineIcon,
  UploadIcon,
  UserGroupIcon,
  WarningIcon,
  WorkspacesIcon,
  ZoomInIcon,
  ZoomOutIcon,
  ZoomResetIcon,
  type LeafenIcon,
} from "@leafen/shared-web/icons";
import type { Kind } from "./format";

/** The folder drawn, and what is cut out of it: the person of one shared with others, the no-entry mark of one whose access is limited. */
const FOLDER_SHAPE = "M3 6.5A1.5 1.5 0 0 1 4.5 5H9l2 2h8.5A1.5 1.5 0 0 1 21 8.5v9a1.5 1.5 0 0 1-1.5 1.5h-15A1.5 1.5 0 0 1 3 17.5z";
const FOLDER_PERSON = "M15 9.6a1.7 1.7 0 1 0 0 3.4 1.7 1.7 0 0 0 0-3.4zM11.6 16.6c0-1.6 1.7-2.5 3.4-2.5s3.4.9 3.4 2.5z";
const FOLDER_NO_ENTRY = "M15.2 9.2a3.9 3.9 0 1 0 0 7.8 3.9 3.9 0 0 0 0-7.8zM15.2 10.3a2.8 2.8 0 1 1 0 5.6 2.8 2.8 0 0 1 0-5.6zM13.6 12.6h3.2v1h-3.2z";

/** Drawn here, as the shared set has none yet: what is put on a PDF to sign — a signature over its line, and a box for words —, and a mark. */
const signing = (path: string): LeafenIcon =>
  function SigningIcon({ size = 20, className, label }) {
    return (
      <svg
        className={className} width={size} height={size} viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth={1.25} strokeLinecap="round" strokeLinejoin="round"
        role={label ? "img" : undefined} aria-label={label} aria-hidden={label ? undefined : true}
      >
        <path d={path} />
      </svg>
    );
  };
const SignatureIcon = signing("M2.5 16.5h15M5 13.5C8 10 10.2 6.6 9.8 4.3 9.5 2.6 7.4 2.9 6.7 5.2c-.8 2.700-.3 6.800 1.500 7.800 1.700.900 2.700-3.300 4-3.300 1.100 0 .600 2.500 1.800 2.500.900 0 1.200-1 2.500-1");
const SignedTextIcon = signing("M4.500 4.500h11v11h-11zM3 3h3v3H3zM14 3h3v3h-3zM3 14h3v3H3zM14 14h3v3h-3zM7.500 8h5M10 8v4.500");

/** The no-entry mark of a folder's icon (FOLDER_NO_ENTRY), alone. */
const NoEntryIcon = signing("M10 3a7 7 0 1 0 0 14 7 7 0 0 0 0-14zM7 10h6");

/**
 * Also drawn here: the marks that are no line drawing of a thing, on its 24 grid. The solid triangle a menu drops from,
 * beside a folder's name and in a filter chip — 10 across at 24, 7.5 at 18 —, and the one a menu's line points to its submenu
 * with, its corners rounded as the set's are; and the sort button's three lines, each half as long again as the one under it.
 */
const triangle = (path: string, glyph?: string): LeafenIcon =>
  function TriangleIcon({ size = 24, className, label }) {
    return (
      <svg
        className={className} width={size} height={size} viewBox="0 0 24 24" fill="currentColor" stroke="currentColor" strokeWidth={1} strokeLinejoin="round" data-leafen-icon-glyph={glyph}
        role={label ? "img" : undefined} aria-label={label} aria-hidden={label ? undefined : true}
      >
        <path d={path} />
      </svg>
    );
  };
const DropIcon = triangle("M7.7 10.5h8.6L12 14.3z");
const SubmenuIcon = triangle("M10.5 7.7v8.6l3.8-4.3z", "submenu");
function SortLinesIcon({ size = 24, className, label }: Parameters<LeafenIcon>[0]) {
  return (
    <svg
      className={className} width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={1.5} strokeLinecap="round"
      role={label ? "img" : undefined} aria-label={label} aria-hidden={label ? undefined : true}
    >
      <path d="M3.75 7h16.5M3.75 12h10.5M3.75 17h4.5" />
    </svg>
  );
}

const icons = {
  menu: MenuIcon,
  search: SearchIcon,
  tune: SearchOptionsIcon,
  help: HelpIcon,
  settings: SettingsIcon,
  skipBack: SkipBackIcon,
  captions: CaptionsIcon,
  skipForward: RotateIcon,
  plus: PlusIcon,
  // A minus, which the shared set draws as its divider's line.
  minus: DividerIcon,
  home: HomeIcon,
  activity: NotificationsIcon,
  workspaces: WorkspacesIcon,
  drive: DriveIcon,
  sharedDrive: SharedDriveIcon,
  people: PeopleIcon,
  person: PersonIcon,
  group: UserGroupIcon,
  building: ExternalIcon,
  globe: GlobeIcon,
  limited: LimitedFolderIcon,
  noEntry: NoEntryIcon,
  signature: SignatureIcon,
  initials: StampIcon,
  textField: SignedTextIcon,
  mail: EnvelopeIcon,
  send: SendIcon,
  clock: ClockIcon,
  lock: LockIcon,
  star: StarIcon,
  spam: SpamIcon,
  trash: TrashIcon,
  cloud: StorageIcon,
  admin: AdminIcon,
  list: BulletListIcon,
  grid: GridIcon,
  apps: AppsIcon,
  robot: RobotIcon,
  info: InfoIcon,
  shield: ShieldIcon,
  palette: AppearanceIcon,
  close: CloseIcon,
  down: CaretDownIcon,
  left: CaretLeftIcon,
  right: CaretRightIcon,
  arrowRight: ArrowRightIcon,
  arrowDown: ArrowDownIcon,
  notHelpful: NotHelpfulIcon,
  up: CaretUpIcon,
  more: MoreVerticalIcon,
  dots: MoreIcon,
  share: AddPersonIcon,
  download: DownloadIcon,
  edit: EditIcon,
  link: LinkIcon,
  move: MoveIcon,
  copy: CopyIcon,
  open: OpenInNewIcon,
  check: CheckIcon,
  checkCircle: CheckCircleIcon,
  back: ArrowLeftIcon,
  upload: UploadIcon,
  folder: FolderIcon,
  folderUpload: FolderUploadIcon,
  newFolder: NewFolderIcon,
  file: FileIcon,
  shortcut: ShortcutIcon,
  eye: EyeIcon,
  keyboard: KeyboardIcon,
  restore: HistoryIcon,
  zoomIn: ZoomInIcon,
  zoomOut: ZoomOutIcon,
  fullScreen: FullScreenIcon,
  picture: PictureIcon,
  sidePane: SidePaneIcon,
  zoomReset: ZoomResetIcon,
  warning: WarningIcon,
  tag: LabelIcon,
  // A file that is on this device, and the server being away.
  onDevice: OnDeviceIcon,
  computer: ComputerIcon,
  offline: OfflineIcon,
  // A label's fields, by their kind.
  oneOf: PickOneIcon,
  someOf: ChecklistIcon,
  number: NumberFieldIcon,
  date: CalendarIcon,
  text: TextFieldIcon,
  bold: BoldIcon,
  italic: ItalicIcon,
  underline: UnderlineIcon,
  comment: CommentIcon,
  code: CodeIcon,
  play: PlayIcon,
  pause: PauseIcon,
  speaker: SpeakerIcon,
  speakerOff: SpeakerOffIcon,
  reopen: RefreshIcon,
  // The Activity page's refresh: one round arrow.
  refresh: RotateIcon,
  print: PrintIcon,
  sort: SortIcon,
  sortLines: SortLinesIcon,
  drop: DropIcon,
  submenu: SubmenuIcon,
  trend: TrendIcon,
  shareHistory: ShareHistoryIcon,
} satisfies Record<string, LeafenIcon>;

export type IconName = keyof typeof icons;

/** An icon at one of the drive's places: filled for a chosen or on state, such as a starred star. */
export function Icon({ name, size = 20, filled = false, label }: { name: IconName; size?: number; filled?: boolean; label?: string }) {
  const Drawn = icons[name];
  return <Drawn className="icon" size={size} filled={filled} label={label} />;
}

/** The colour the Drive API gives a folder no one coloured: such a folder takes the palette's. */
export const API_FOLDER_COLOR = "#8f8f8f"; // check-colors: data — the API's value, not a colour this screen picks

const tiles: Record<Kind, { letter: string; color: string }> = {
  folder: { letter: "", color: "var(--kind-folder)" },
  shortcut: { letter: "↗", color: "var(--kind-shortcut)" },
  word: { letter: "W", color: "var(--kind-word)" },
  excel: { letter: "X", color: "var(--kind-excel)" },
  csv: { letter: "CSV", color: "var(--kind-excel)" },
  tsv: { letter: "CSV", color: "var(--kind-excel)" },
  powerpoint: { letter: "P", color: "var(--kind-powerpoint)" },
  hangul: { letter: "한", color: "var(--kind-hangul)" },
  pdf: { letter: "PDF", color: "var(--kind-pdf)" },
  image: { letter: "▣", color: "var(--kind-image)" },
  video: { letter: "▶", color: "var(--kind-video)" },
  audio: { letter: "♪", color: "var(--kind-audio)" },
  archive: { letter: "Z", color: "var(--kind-archive)" },
  text: { letter: "T", color: "var(--kind-text)" },
  file: { letter: "", color: "var(--kind-file)" },
};

type KindIconProps = {
  kind: Kind; color?: string; size?: number; shortcut?: boolean;
  /** Shared with others, which a folder's own icon shows. */
  shared?: boolean;
  /** Its access is limited, which a folder's own icon shows before that it is shared. */
  limited?: boolean;
};

/** A list row's mark: a file's 16 across in its slot of 24, a folder's the slot's width. */
export const rowMarkSize = (kind: Kind) => (kind === "folder" ? 24 : 16);

/** A file's kind as a small tile; a folder as a folder, in its color. */
export function KindIcon({ kind, color, size = 20, shortcut = false, shared = false, limited = false }: KindIconProps) {
  if (kind === "folder") {
    return (
      <span className="kind-icon" aria-hidden style={{ width: size, height: size }}>
        <svg width={size} height={size} viewBox="0 0 24 24" aria-hidden>
          <path d={FOLDER_SHAPE + (limited ? FOLDER_NO_ENTRY : shared ? FOLDER_PERSON : "")} fillRule="evenodd" style={{ fill: color && color.toLowerCase() !== API_FOLDER_COLOR ? color : "var(--kind-folder)" }} />
        </svg>
        {shortcut && <span className="kind-shortcut">↗</span>}
      </span>
    );
  }
  const tile = tiles[kind];
  if (!tile.letter) {
    return (
      <span className="kind-icon" aria-hidden style={{ width: size, height: size, color: tile.color }}>
        <Icon name="file" size={size} />
        {shortcut && <span className="kind-shortcut">↗</span>}
      </span>
    );
  }
  return (
    <span className="kind-icon kind-tile" aria-hidden style={{ width: size, height: size, background: tile.color, fontSize: tile.letter.length > 1 ? size * 0.3 : size * 0.55 }}>
      {tile.letter}
      {shortcut && <span className="kind-shortcut">↗</span>}
    </span>
  );
}
