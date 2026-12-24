// Renaming an agent's code channel from its header or its row in the sidebar:
// the channel's name edited in the window its details have.
import { EditDialog, type Info } from "./ChannelEdit";
import type { Words } from "./words";

export function CodeRename({ t, channel, onClose }: { t: Words; channel: { id: string; name: string; isPrivate?: boolean }; onClose: () => void }) {
  const info = { id: channel.id, name: channel.name, is_private: Boolean(channel.isPrivate), record_channel: { record_type: "agent_channel" } } as Info;
  // The window draws the new name itself, everywhere it shows.
  return <EditDialog t={t} info={info} editing="name" onClose={onClose} onDrawn={() => undefined} onSaved={onClose} />;
}
