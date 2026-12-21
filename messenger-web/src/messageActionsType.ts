// What the reader does to a message (Message.tsx draws it; messageActions.ts
// does it).
import type { ShownMessage } from "./Message";
import type { PreviewBlock } from "./LinkPreview";

export type MessageActions = {
  me: string;
  onReact: (ts: string, emoji: string, add: boolean) => void;
  // One that wasn't sent, by the ID it has here: sent again, or deleted.
  onSendAgain?: (client: string) => void;
  onDropSend?: (client: string) => void;
  onThread?: (ts: string) => void;
  // What went wrong (null when it went), the edit box kept open when it did.
  onEdit: (ts: string, text: string, blocks?: string) => Promise<string | null> | void;
  onDelete: (ts: string) => void;
  // A button of a bot's message pressed, by what it carries.
  onPress?: (ts: string, value: string) => Promise<void>;
  onPin: (ts: string, pin: boolean) => void;
  // One's own reply sent to its channel as well, or taken out of it again.
  onBroadcast?: (reply: ShownMessage, on: boolean) => void;
  // A message's open to-do; a reminder set on it (null: done); the to-dos.
  todoAt?: (ts: string) => { due?: number } | undefined;
  onRemind?: (ts: string, due: Date | null | undefined) => void;
  onOpenTodos?: () => void;
  onSave: (ts: string, save: boolean) => void;
  // Marking it unread, forwarding it elsewhere, and copying its link.
  onMarkUnread?: (ts: string) => void;
  onForward?: (message: ShownMessage) => void;
  onCopyLink?: (ts: string) => void;
  // A link's preview taken off the reader's own message.
  onRemovePreview?: (ts: string, id: number, block: PreviewBlock) => void;
  // Whether the reader left a draft in a message's thread.
  threadDraftAt?: (ts: string) => boolean;
};
