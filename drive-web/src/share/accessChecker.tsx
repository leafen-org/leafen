// What the access checker offers when people are named who can't open a file
// yet, beside sharing it with them alone: opening it to the first target
// audience, or to anyone with the link, as far as the organization lets it.
import { useEffect, useState } from "react";
import { api, type DriveFile, type Permission } from "../api";
import { audienceName, setGeneral, useOrganization } from "./GeneralAccess";
import { sharingApi, type TargetAudience } from "./sharingApi";

export type Wider = { audience: TargetAudience | null; anyone: boolean };

/** What may be offered for a file, nothing until it is read. */
export function useWider(file: DriveFile): Wider & { name: string } {
  const organization = useOrganization();
  const [wider, setWider] = useState<Wider>({ audience: null, anyone: false });
  useEffect(() => {
    let live = true;
    sharingApi.beside(file.id).then(({ leafenGeneral: general }) => {
      const offers = general?.checkerOffers ?? [];
      if (live) setWider({ audience: offers.includes("domain") ? general?.targetAudiences?.[0] ?? null : null, anyone: offers.includes("anyone") });
    }, () => undefined);
    return () => {
      live = false;
    };
  }, [file.id]);
  return { ...wider, name: wider.audience ? audienceName(wider.audience, organization) : "" };
}

/** Opens a file to an audience, or to anyone with the link, in place of what its link opened it to. */
export async function openTo(file: DriveFile, audience: TargetAudience | null, role: Permission["role"]) {
  const { permissions } = await api.permissions(file.id);
  await setGeneral(file, permissions, audience ? { scope: "domain", domain: audience.domain } : { scope: "anyone" }, role);
}
