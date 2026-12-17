// Who can open a link handed on, under every messenger window that hands one
// on (the invitation link, the links of invitations sent): the documents'
// share window's words (shared-web serverFacts' reachSaid), and for the
// server's administrator the way to the setting that lets others in.
import { reachSaid, useServerFacts } from "@leafen/shared-web/serverFacts";
import { useServerAdministrator } from "@leafen/shared-web/serverAdministrator";

export function ReachLine(props: { shown?: boolean }) {
  const facts = useServerFacts();
  const administrator = useServerAdministrator();
  const reach = props.shown !== false && facts ? reachSaid(facts.reach) : null;
  if (!reach) return null;
  return (
    <p className="m-invite-reach" role="note">
      {reach.line}
      {administrator && <> <button type="button" className="m-link-button" onClick={() => window.location.assign(reach.href)}>{reach.fix}</button></>}
    </p>
  );
}
