// /office/<kind>/d/<file>/send: what was changed in a file on this device
// while the drive couldn't be reached, sent to it out of sight in a frame of
// the drive's page, which is told what became of it.
import { useEffect } from "react";
import { sendHere, type Sent } from "./offline";

export function SendPage({ fileId }: { fileId: string }) {
  useEffect(() => {
    const told = (how: Sent) => window.parent.postMessage({ leafenOffice: "sent", fileId, how }, window.location.origin);
    sendHere(fileId).then(told, () => told("failed"));
  }, [fileId]);
  return null;
}
