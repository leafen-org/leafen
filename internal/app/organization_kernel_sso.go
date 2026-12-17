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
	CompanyGroupListResponse           = companyGroupListResponse
	CompanyGroupInput                  = companyGroupInput
	CompanyGroupMembersInput           = companyGroupMembersInput
	APIErrorField                      = apiErrorField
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
	SSOConnectionDomainsSQL            = ssoConnectionDomainsSQL
	ServerVerifiedDomainsSQL           = serverVerifiedDomainsSQL
	JoinSSOArrivalWorkspaces           = joinSSOArrivalWorkspaces
	OrganizationCompanyGroupSQL        = organizationCompanyGroupSQL
	CompanyPeopleChanged               = companyPeopleChanged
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
)
