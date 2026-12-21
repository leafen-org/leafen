// ⌘.: the right pane closed, or the one closed last opened again, as Slack's
// — a thread, a profile, a user group, the keyboard shortcuts —, a thread
// only while its conversation is the open one.
import { useEffect, useRef } from "react";

export function usePaneAgain(o: {
  conversation: string | undefined;
  thread: string | undefined;
  profile: string | null;
  usergroup: string | null;
  shortcuts: boolean;
  openThread: (ts: string) => void;
  openProfile: (id: string) => void;
  openUsergroup: (id: string) => void;
  openShortcuts: () => void;
}): () => void {
  const last = useRef<(() => void) | null>(null);
  const now = useRef(o);
  now.current = o;
  useEffect(() => {
    const { conversation, thread, profile, usergroup, shortcuts } = o;
    if (profile) last.current = () => now.current.openProfile(profile);
    else if (usergroup) last.current = () => now.current.openUsergroup(usergroup);
    else if (shortcuts) last.current = () => now.current.openShortcuts();
    else if (thread) last.current = () => void (now.current.conversation === conversation && now.current.openThread(thread));
  }, [o.conversation, o.thread, o.profile, o.usergroup, o.shortcuts]);
  return () => last.current?.();
}
