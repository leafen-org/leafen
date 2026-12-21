// The messenger's icons: every one from Leafen's one set for the services'
// screens (@leafen/shared-web/icons — Phosphor drawn by one rule), in the
// original's places and sizes, named here as the screens call them. A chosen
// or on state is drawn filled (filled), nothing else.
import {
  AddPersonIcon,
  ArchiveIcon,
  ArrowDownIcon,
  ArrowLeftIcon,
  ArrowRightIcon,
  ArrowUpIcon,
  BoardIcon,
  BoldIcon,
  BookmarkIcon,
  BrokenPictureIcon,
  PictureIcon,
  BroomIcon,
  BulletListIcon,
  CalendarIcon,
  CanvasIcon,
  CaretDownIcon,
  BracesIcon,
  CaretLeftIcon,
  CaretRightIcon,
  CaretUpIcon,
  ChannelIcon,
  CheckCircleIcon,
  CheckIcon,
  ChecklistIcon,
  ClockIcon,
  CloseIcon,
  CodeBlockIcon,
  CodeIcon,
  ComposeIcon,
  ComputerIcon,
  CopyIcon,
  DirectMessagesIcon,
  DirectoryIcon,
  DividerIcon,
  DoNotDisturbIcon,
  DownloadIcon,
  EditIcon,
  EmojiIcon,
  EraserIcon,
  FilesIcon,
  FilterIcon,
  FolderIcon,
  FormattingIcon,
  GiftIcon,
  ManyChecksIcon,
  SparkleIcon,
  ForwardIcon,
  HelpIcon,
  HistoryIcon,
  HomeIcon,
  HourglassIcon,
  HuddleIcon,
  InfoIcon,
  LightIcon,
  ItalicIcon,
  ExternalIcon,
  LinkIcon,
  ListTableIcon,
  LockIcon,
  MentionIcon,
  MicrophoneIcon,
  MicrophoneOffIcon,
  VideoOffIcon,
  ScreenShareIcon,
  LeaveCallIcon,
  MoreIcon,
  MoreVerticalIcon,
  NotificationsIcon,
  NumberedListIcon,
  OpenInNewIcon,
  ParagraphIcon,
  PeopleIcon,
  PersonIcon,
  PinIcon,
  PlayIcon,
  PlusIcon,
  ProhibitIcon,
  QuoteIcon,
  SearchIcon,
  SearchOptionsIcon,
  SendIcon,
  SettingsIcon,
  SlashCommandIcon,
  SortIcon,
  SpeakerIcon,
  StarIcon,
  StopIcon,
  StrikethroughIcon,
  ThreadIcon,
  TrashIcon,
  UnderlineIcon,
  VideoIcon,
  ZoomInIcon,
  ZoomOutIcon,
  EnvelopeIcon,
  FileIcon,
  PdfIcon,
  UndoIcon,
  HeadingOneIcon,
  HeadingTwoIcon,
  HeadingThreeIcon,
  PhoneIcon,
  UploadIcon,
  CloudUploadIcon,
  EyeIcon,
  EyeSlashIcon,
  WorkflowIcon,
  AppsIcon,
  RobotIcon,
  RefreshIcon,
  VipIcon,
  WarningIcon,
  TextFieldIcon,
  NumberFieldIcon,
  PickOneIcon,
  RotateIcon,
  SidePaneIcon,
} from "@leafen/shared-web/icons";

export const ArrowLeft = ArrowLeftIcon;
export const ArrowRight = ArrowRightIcon;
export const ArrowUp = ArrowUpIcon;
export const ArrowDown = ArrowDownIcon;
export const Clock = ClockIcon;
export const History = HistoryIcon;
export const Hourglass = HourglassIcon;
export const Search = SearchIcon;
export const Help = HelpIcon;
export const Home = HomeIcon;
export const Bubbles = DirectMessagesIcon;
export const Bell = NotificationsIcon;
/** A bell struck through: muted, as Slack's (the set's bell, a line drawn over it). */
export const BellOff = ({ size = 18 }: { size?: number }) => (
  <span className="m-bell-off" style={{ width: size, height: size }}>
    <NotificationsIcon size={size} />
  </span>
);
export const Files = FilesIcon;
export const Pdf = PdfIcon;
export const File = FileIcon;
export const Undo = UndoIcon;
export const HeadingOne = HeadingOneIcon;
export const HeadingTwo = HeadingTwoIcon;
export const HeadingThree = HeadingThreeIcon;
export const Dots = MoreIcon;
export const Kebab = MoreVerticalIcon;
export const Plus = PlusIcon;
export const Play = PlayIcon;
export const Moon = DoNotDisturbIcon;
// The light color mode (환경설정 › 모양).
export const Sun = LightIcon;
export const Compose = ComposeIcon;
export const Edit = EditIcon;
export const Gear = SettingsIcon;
export const Thread = ThreadIcon;
export const Headphones = HuddleIcon;
export const Send = SendIcon;
export const Directory = DirectoryIcon;
export const Hash = ChannelIcon;
export const Caret = CaretDownIcon;
export const CaretRight = CaretRightIcon;
export const CaretLeft = CaretLeftIcon;
export const CaretUp = CaretUpIcon;
export const Star = StarIcon;
export const Person = PersonIcon;
export const People = PeopleIcon;
export const Bold = BoldIcon;
export const Italic = ItalicIcon;
export const Underline = UnderlineIcon;
export const Strike = StrikethroughIcon;
export const Paragraph = ParagraphIcon;
export const OrderedList = NumberedListIcon;
export const BulletList = BulletListIcon;
export const Quote = QuoteIcon;
export const Braces = BracesIcon;
export const Code = CodeIcon;
export const CodeBlock = CodeBlockIcon;
export const Divider = DividerIcon;
export const Formatting = FormattingIcon;
export const Smile = EmojiIcon;
export const At = MentionIcon;
export const Video = VideoIcon;
export const Expand = ZoomInIcon;
export const Shrink = ZoomOutIcon;
export const Mic = MicrophoneIcon;
export const MicOff = MicrophoneOffIcon;
export const Speaker = SpeakerIcon;
export const Stop = StopIcon;
export const VideoOff = VideoOffIcon;
export const ScreenShare = ScreenShareIcon;
export const External = ExternalIcon;
export const LeaveCall = LeaveCallIcon;
export const Slash = SlashCommandIcon;
export const Close = CloseIcon;
export const Bookmark = BookmarkIcon;
export const Pin = PinIcon;
export const Lock = LockIcon;
// A link or a thing turned off (⊘), as Slack draws it.
export const Prohibit = ProhibitIcon;
export const Check = CheckIcon;
export const PersonPlus = AddPersonIcon;
export const Archive = ArchiveIcon;
export const Trash = TrashIcon;
export const Download = DownloadIcon;
export const CheckCircle = CheckCircleIcon;
export const Eraser = EraserIcon;
export const Broom = BroomIcon;
export const Filter = FilterIcon;
export const Sort = SortIcon;
export const Forward = ForwardIcon;
export const Copy = CopyIcon;
export const OpenInNew = OpenInNewIcon;
export { LinkIcon };
// A form's kinds of question, as its card lists them.
export const TextField = TextFieldIcon;
export const NumberField = NumberFieldIcon;
export const PickOne = PickOneIcon;
export const Canvas = CanvasIcon;
export const Checklist = ChecklistIcon;
export const ManyChecks = ManyChecksIcon;
export const Gift = GiftIcon;
export const Sparkle = SparkleIcon;
export const ListTable = ListTableIcon;
export const Info = InfoIcon;
export const Calendar = CalendarIcon;
export const Board = BoardIcon;
export const Envelope = EnvelopeIcon;
// Slack's Unreads row and page: a page of what waits.
export const Unreads = FileIcon;
export const Phone = PhoneIcon;
// The workspace menu's "데스크톱 앱 열기".
export const Computer = ComputerIcon;
export const CheckBox = ChecklistIcon;
export const Upload = UploadIcon;
export const CloudUpload = CloudUploadIcon;
export const Eye = EyeIcon;
export const EyeOff = EyeSlashIcon;
// A list's views ("모든 항목") and its "보기 편집".
export const Folder = FolderIcon;
export const Sliders = SearchOptionsIcon;
export const Vip = VipIcon;
export const Warning = WarningIcon;
export const Rotate = RotateIcon;
export const SidePane = SidePaneIcon;
export const BrokenPicture = BrokenPictureIcon;
export const Picture = PictureIcon;
export const Workflow = WorkflowIcon;
export const Apps = AppsIcon;
export const Robot = RobotIcon;
export const Refresh = RefreshIcon;
