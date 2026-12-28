// Leafen's icons for messages, talk and text formatting — part of the
// services' one set (icons.tsx), drawn by its rule.
import {
  ArrowClockwise,
  ArrowCounterClockwise,
  ArrowsClockwise,
  At,
  BracketsCurly,
  ChatCenteredText,
  ChatText,
  Chats,
  ClosedCaptioning,
  Code,
  CodeBlock,
  Hash,
  Headphones,
  IdentificationCard,
  Image,
  ImageBroken,
  Laptop,
  ListNumbers,
  Megaphone,
  Microphone,
  MicrophoneSlash,
  Minus,
  MonitorArrowUp,
  PaintBrush,
  PaperPlaneRight,
  Paragraph,
  PersonSimpleCircle,
  PhoneDisconnect,
  Plug,
  Quotes,
  SidebarSimple,
  Smiley,
  SpeakerHigh,
  SpeakerSlash,
  Square,
  SquareSplitHorizontal,
  Sun,
  TextAa,
  TextB,
  TextHOne,
  TextHThree,
  TextHTwo,
  TextItalic,
  TextStrikethrough,
  TextUnderline,
  ThumbsDown,
  VideoCamera,
  VideoCameraSlash,
} from "@phosphor-icons/react";
import { draw, drawnOver, lineMark, type LeafenIcon } from "./iconRule";

// Messages and talk.
/** A channel, a hash. */
export const ChannelIcon: LeafenIcon = (props) => lineMark(Hash, "channel", props);
/** Direct messages, two speech bubbles. */
export const DirectMessagesIcon: LeafenIcon = (props) => draw(Chats, "direct-messages", props);
/** A thread of replies. */
export const ThreadIcon: LeafenIcon = (props) => draw(ChatText, "thread", props);
/** No help to the person: a thumb turned down. */
export const NotHelpfulIcon: LeafenIcon = (props) => draw(ThumbsDown, "not-helpful", props);
/** Comments on a document. */
export const CommentIcon: LeafenIcon = (props) => draw(ChatCenteredText, "comment", props);
/** A call to everyone in a place. */
export const MegaphoneIcon: LeafenIcon = (props) => draw(Megaphone, "megaphone", props);
export const SendIcon: LeafenIcon = (props) => draw(PaperPlaneRight, "send", props);
/** A call by voice, headphones. */
export const HuddleIcon: LeafenIcon = (props) => draw(Headphones, "huddle", props);
export const VideoIcon: LeafenIcon = (props) => draw(VideoCamera, "video", props);
export const VideoOffIcon: LeafenIcon = (props) => draw(VideoCameraSlash, "video-off", props);
export const MicrophoneIcon: LeafenIcon = (props) => draw(Microphone, "microphone", props);
export const MicrophoneOffIcon: LeafenIcon = (props) => draw(MicrophoneSlash, "microphone-off", props);
/** Shows one's screen to the others, an arrow up a monitor. */
export const ScreenShareIcon: LeafenIcon = (props) => draw(MonitorArrowUp, "screen-share", props);
/** What is said, written as it is said. */
export const CaptionsIcon: LeafenIcon = (props) => draw(ClosedCaptioning, "captions", props);
/** Sound, a speaker. */
export const SpeakerIcon: LeafenIcon = (props) => draw(SpeakerHigh, "speaker", props);
export const SpeakerOffIcon: LeafenIcon = (props) => draw(SpeakerSlash, "speaker-off", props);
/** Leaves a call, a phone hung up. */
export const LeaveCallIcon: LeafenIcon = (props) => draw(PhoneDisconnect, "leave-call", props);
/** How the screens look, a paint brush. */
export const AppearanceIcon: LeafenIcon = (props) => draw(PaintBrush, "appearance", props);
/** What helps those who see, hear or press otherwise, a person with their arms spread. */
export const AccessibilityIcon: LeafenIcon = (props) => draw(PersonSimpleCircle, "accessibility", props);
/** Other accounts and services one has joined to this, a plug. */
export const PlugIcon: LeafenIcon = (props) => draw(Plug, "plug", props);
/** The way about the screens, a window with its bar at the side. */
export const SidebarIcon: LeafenIcon = (props) => draw(SidebarSimple, "sidebar", props);
/** The light look, a sun. */
export const LightIcon: LeafenIcon = (props) => draw(Sun, "light", props);
/** The computer's own look, or the computer itself. */
export const ComputerIcon: LeafenIcon = (props) => draw(Laptop, "computer", props);
export const PictureIcon: LeafenIcon = (props) => draw(Image, "picture", props);
/** A picture that couldn't be had. */
export const BrokenPictureIcon: LeafenIcon = (props) => draw(ImageBroken, "broken-picture", props);
/** A person whose messages always come through, an identification card. */
export const VipIcon: LeafenIcon = (props) => draw(IdentificationCard, "vip", props);
/** Reads again, two arrows round. */
export const RefreshIcon: LeafenIcon = (props) => draw(ArrowsClockwise, "refresh", props);
/** Turns a picture a quarter to the right, one arrow round. */
export const RotateIcon: LeafenIcon = (props) => draw(ArrowClockwise, "rotate", props);
/** Shows or hides what stands at the side of a thing. */
export const SidePaneIcon: LeafenIcon = (props) => draw(SquareSplitHorizontal, "side pane", props);
/** Goes back in a film, one arrow round the other way (the player writes its seconds inside). */
export const SkipBackIcon: LeafenIcon = (props) => draw(ArrowCounterClockwise, "skip back", props);
export const EmojiIcon: LeafenIcon = (props) => draw(Smiley, "emoji", props);
/** Mentions someone, an at sign. */
export const MentionIcon: LeafenIcon = (props) => draw(At, "mention", props);
/** Commands typed after a slash: a slash in a square. */
export const SlashCommandIcon: LeafenIcon = (props) => drawnOver(Square, "slash-command", "M152 84 104 172", props);

// Text formatting.
export const BoldIcon: LeafenIcon = (props) => lineMark(TextB, "bold", props);
export const ItalicIcon: LeafenIcon = (props) => lineMark(TextItalic, "italic", props);
export const UnderlineIcon: LeafenIcon = (props) => lineMark(TextUnderline, "underline", props);
export const StrikethroughIcon: LeafenIcon = (props) => lineMark(TextStrikethrough, "strikethrough", props);
export const ParagraphIcon: LeafenIcon = (props) => draw(Paragraph, "paragraph", props);
/** A large, a middle and a small heading, as a line's kind. */
export const HeadingOneIcon: LeafenIcon = (props) => draw(TextHOne, "heading-one", props);
export const HeadingTwoIcon: LeafenIcon = (props) => draw(TextHTwo, "heading-two", props);
export const HeadingThreeIcon: LeafenIcon = (props) => draw(TextHThree, "heading-three", props);
export const NumberedListIcon: LeafenIcon = (props) => lineMark(ListNumbers, "numbered-list", props);
export const QuoteIcon: LeafenIcon = (props) => draw(Quotes, "quote", props);
export const BracesIcon: LeafenIcon = (props) => lineMark(BracketsCurly, "braces", props);
export const CodeIcon: LeafenIcon = (props) => lineMark(Code, "code", props);
export const CodeBlockIcon: LeafenIcon = (props) => lineMark(CodeBlock, "code-block", props);
/** A divider line. */
export const DividerIcon: LeafenIcon = (props) => lineMark(Minus, "divider", props);
/** The formatting tools, "Aa". */
export const FormattingIcon: LeafenIcon = (props) => lineMark(TextAa, "formatting", props);
