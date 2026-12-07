/**
 * The server's commercial license as GET /admin/commercial-license answers it
 * (internal/app/commercial_license_routes.go): the file it holds, whether it
 * holds today and why not, the members set against its seats and when its
 * number was last checked against the revoked ones.
 */
export type CommercialLicenseState = "none" | "held" | "not_yet" | "ended" | "other_company" | "revoked" | "unverified";

export type CommercialLicense = {
  state: CommercialLicenseState;
  held: boolean;
  reason?: string;
  license?: {
    number: string;
    issuedOn: string;
    validFrom: string;
    validUntil: string;
    licensee: string;
    country: string;
    emailDomain?: string;
    ownerEmail?: string;
    seats: number;
    temporary?: boolean;
    support: string;
    addedAt: string;
  };
  members?: { members: number; seats: number; note: string };
  revocations?: { list?: string; numberHash: string; checkedAt?: string };
  page: string;
};
