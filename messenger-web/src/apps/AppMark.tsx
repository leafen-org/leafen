// An app's picture beside its name: its own, or any app's face.
import { AppFace } from "../ui";

export function AppMark({ app, size }: { app: { id?: string; name?: string; image?: string } | undefined; size: number }) {
  return app?.image ? <img className="m-avatar" src={app.image} alt="" width={size} height={size} /> : <AppFace size={size} />;
}
