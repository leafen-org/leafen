package app

// The core names the organization module uses for the server's sign-in —
// its SSO connections, verified domains, directories' people and company
// groups (sso_connections.go) — exported for it alone, beside
// organization_kernel.go. A managed user's deletion names a service that
// keeps their account (AccountDeletionKeeping), as the person's own does.

type (
	AccountDeletionKeeping             = accountDeletionKeeping
	SSOAuthority                       = ssoAuthority
	SSOConnectionResponse              = ssoConnectionResponse
	SSOConnectionAdministratorResponse = ssoConnectionAdministratorResponse
	SSOConnectionAdministratorsInput   = ssoConnectionAdministratorsInput
	SSOConnectionInput                 = ssoConnectionInput
	SSONoticeResponse                  = ssoNoticeResponse
	ServerDomainResponse               = serverDomainResponse
	ServerDomainInput                  = serverDomainInput
	ServerDomainChangeInput            = serverDomainChangeInput
	CompanyGroupResponse               = companyGroupResponse
	CompanyGroupMemberResponse         = companyGroupMemberResponse
	CompanyGroupCandidateResponse      = companyGroupCandidateResponse
	CompanyGroupCandidatesResponse     = companyGroupCandidatesResponse
	CompanyGroupListResponse           = companyGroupListResponse
	CompanyGroupInput                  = companyGroupInput
	CompanyGroupMembersInput           = companyGroupMembersInput
	APIErrorField                      = apiErrorField
	CompanyGroupChange                 = companyGroupChange
	SSODirectoryProblem                = ssoDirectoryProblem
	SSOGroupsClaimSettings             = ssoGroupsClaimSettings
	SSOGroupsClaimInput                = ssoGroupsClaimInput
)

const (
	SSOConnectionsTable                  = ssoConnectionsTable
	SSOConnectionNoticesTable            = ssoConnectionNoticesTable
	SSOPeopleTable                       = ssoPeopleTable
	ManagedUserSuspensionsTable          = managedUserSuspensionsTable
	ManagedUserPoliciesTable             = managedUserPoliciesTable
	SSONoticeKindDomainKept              = ssoNoticeKindDomainKept
	SSONoticeKindDomainDropped           = ssoNoticeKindDomainDropped
	CompanyGroupSourceSCIM               = companyGroupSourceSCIM
	CompanyGroupSourceAdmin              = companyGroupSourceAdmin
	CompanyGroupSourceClaim              = companyGroupSourceClaim
	CompanyGroupMade                     = companyGroupMade
	ServerCompanyGroupsID                = serverCompanyGroupsID
	CompanyGroupRenamed                  = companyGroupRenamed
	CompanyGroupDeleted                  = companyGroupDeleted
	CompanyGroupJoined                   = companyGroupJoined
	CompanyGroupLeft                     = companyGroupLeft
	CompanyGroupTakenOver                = companyGroupTakenOver
	CompanyGroupChangeBySCIM             = companyGroupChangeBySCIM
	CompanyGroupChangeByAdmin            = companyGroupChangeByAdmin
	CompanyGroupChangeByExpiry           = companyGroupChangeByExpiry
	SSODirectorySourceSCIM               = ssoDirectorySourceSCIM
	SSOProblemRequestRefused             = ssoProblemRequestRefused
	SSOProblemTokenRevoked               = ssoProblemTokenRevoked
	SSOProblemTokenExpired               = ssoProblemTokenExpired
	SSOProblemSCIMOff                    = ssoProblemSCIMOff
	SSOGroupsClaimNameRunes              = ssoGroupsClaimNameRunes
	SSOGroupsClaimPrefixRunes            = ssoGroupsClaimPrefixRunes
	SSOGroupsClaimValidDaysMost          = ssoGroupsClaimValidDaysMost
	SSOGroupsClaimsTable                 = ssoGroupsClaimsTable
	ErrorCodeSSOGroupsClaimInvalid       = errorCodeSSOGroupsClaimInvalid
	ErrorCodeSSOConnectionNotFound       = errorCodeSSOConnectionNotFound
	ErrorCodeSSOConnectionNameInvalid    = errorCodeSSOConnectionNameInvalid
	ErrorCodeSSODomainInvalid            = errorCodeSSODomainInvalid
	ErrorCodeSSODomainTaken              = errorCodeSSODomainTaken
	ErrorCodeSSODomainNotFound           = errorCodeSSODomainNotFound
	ErrorCodeSSODomainVerificationFailed = errorCodeSSODomainVerificationFailed
	ErrorCodeSSOAdministratorInvalid     = errorCodeSSOAdministratorInvalid
	ErrorCodeCompanyGroupNotFound        = errorCodeCompanyGroupNotFound
	ErrorCodeCompanyGroupNameInvalid     = errorCodeCompanyGroupNameInvalid
	ErrorCodeCompanyGroupNameTaken       = errorCodeCompanyGroupNameTaken
	ErrorCodeCompanyGroupDirectoryOwned  = errorCodeCompanyGroupDirectoryOwned
	ErrorCodeCompanyGroupMembersInvalid  = errorCodeCompanyGroupMembersInvalid
	// What keeps an account from being deleted, as a managed person's
	// deletion says it (organization_managed_user_deletion.go).
	AccountDeletionBlockerLastAdministrator  = accountDeletionBlockerLastAdministrator
	AccountDeletionBlockerServerOwner        = accountDeletionBlockerServerOwner
	AccountDeletionBlockerLegalHold          = accountDeletionBlockerLegalHold
	AccountDeletionBlockerLegalHoldCustodian = accountDeletionBlockerLegalHoldCustodian
	AccountDeletionBlockerServiceOwnership   = accountDeletionBlockerServiceOwnership
	AccountDeletionBlockerServiceLegalHold   = accountDeletionBlockerServiceLegalHold
)

var (
	ReadSSOAuthority                   = readSSOAuthority
	SSOAuthorityOfRequest              = ssoAuthorityOfRequest
	SSOScopeSQL                        = ssoScopeSQL
	SSOConnectionRowSQL                = ssoConnectionRowSQL
	KeepServerCompanyGroups            = keepServerCompanyGroups
	SSOConnectionDomainsSQL            = ssoConnectionDomainsSQL
	ServerVerifiedDomainsSQL           = serverVerifiedDomainsSQL
	JoinSSOArrivalWorkspaces           = joinSSOArrivalWorkspaces
	OrganizationCompanyGroupSQL        = organizationCompanyGroupSQL
	CompanyGroupCalledInOrgSQL         = companyGroupCalledInOrganizationSQL
	WorkspaceGroupsOfSQL               = workspaceGroupsOfSQL
	WorkspaceGroupRowsSQL              = workspaceGroupRowsSQL
	EveryWorkspaceGroup                = everyWorkspaceGroup
	CompanyPeopleChanged               = companyPeopleChanged
	CompanyGroupsOfPeople              = companyGroupsOfPeople
	SSOExternalWorkspaceSQL            = ssoExternalWorkspaceSQL
	SSOExternalJoinSQL                 = ssoExternalJoinSQL
	SSOProtectedAccountSQL             = ssoProtectedAccountSQL
	SSOAccountProtected                = ssoAccountProtected
	SSOManagedPersonSQL                = ssoManagedPersonSQL
	SSOScopeOf                         = ssoScopeOf
	SSOManagedPersonConnection         = ssoManagedPersonConnection
	SSOConnectionActsOn                = ssoConnectionActsOn
	ErrSSOManagedPersonNotFound        = errSSOManagedPersonNotFound
	ErrSSOManagedPersonProtected       = errSSOManagedPersonProtected
	CreateSSOConnection                = createSSOConnection
	InsertServerAuditLine              = insertServerAuditLine
	AdministratorRequestChangedNothing = administratorRequestChangedNothing
	GiveTurnsBack                      = giveTurnsBack
	ErrSSOConnectionNameInvalid        = errSSOConnectionNameInvalid
	ErrSSOConnectionNotHeld            = errSSOConnectionNotHeld
	APIErrorAboutOnly                  = apiErrorAboutOnly
	RefuseMissingInput                 = refuseMissingInput
	CompanyGroupMemberNowSQL           = companyGroupMemberNowSQL
	PersonAccountSQL                   = personAccountSQL
	AccountFoundSQL                    = accountFoundSQL
	GuestsOfServer                     = guestsOfServer
	PartialIndexKey                    = partialIndexKey
	CompanyGroupMemberKeptSQL          = companyGroupMemberKeptSQL
	CompanyGroupsSynced                = companyGroupsSynced
	NormalizedCompanyGroupName         = normalizedCompanyGroupName
	RecordCompanyGroupChange           = recordCompanyGroupChange
	RecordCompanyGroupPeople           = recordCompanyGroupPeople
	RecordCompanyGroupAudit            = recordCompanyGroupAudit
	CompanyGroupChangesWindow          = companyGroupChangesWindow
	ErrCompanyGroupChangesCursor       = errCompanyGroupChangesCursor
	NoteDirectoryReceived              = noteDirectoryReceived
	NoteDirectoryProblem               = noteDirectoryProblem
	SCIMCheckOf                        = scimCheckOf
	SSOGroupsClaimOf                   = ssoGroupsClaimOf
	ReadSSOGroupsClaimSettings         = readSSOGroupsClaimSettings
)

// What an SSO's completion is refused for where its session opens, as every
// way in is — the account's sign-in limit (auth_session_room.go), an account
// deactivated or being deleted —, how the refusal is said
// (BrowserSessionFailure), and the log of logins it is kept in.
type APIFailureSpec = apiFailureSpec

// SSOReauthAnswer is what a connection's answer to a login gone through
// again to prove it is the person comes to (person_check_sso.go).
type SSOReauthAnswer = ssoReauthAnswer

var (
	ErrAuthSessionCapacity             = errAuthSessionCapacity
	ErrAdministratorAccountDisabled    = errAdministratorAccountDisabled
	ErrAccountBeingDeleted             = errAccountBeingDeleted
	BrowserSessionFailure              = browserSessionFailure
	ErrSSOReauthFailed                 = errSSOReauthFailed
	RecordRejectedAuthAttempt          = recordRejectedAuthAttempt
	RecordRejectedAuthAttemptWithCause = recordRejectedAuthAttemptWithCause
	PasswordTyped                      = passwordTyped
)
