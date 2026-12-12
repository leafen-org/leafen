package app

// The core names the organization module uses for the server's sign-in —
// its SSO connections, verified domains, directories' people and company
// groups (sso_connections.go) — exported for it alone, beside
// organization_kernel.go.

type (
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
)

const (
	SSOConnectionsTable                  = ssoConnectionsTable
	SSOConnectionAdministratorsTable     = ssoConnectionAdministratorsTable
	SSOConnectionNoticesTable            = ssoConnectionNoticesTable
	SSOPeopleTable                       = ssoPeopleTable
	CompanyGroupMembersTable             = companyGroupMembersTable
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
	CreateSSOConnection                = createSSOConnection
	InsertServerAuditLine              = insertServerAuditLine
	AdministratorRequestChangedNothing = administratorRequestChangedNothing
	ErrSSOConnectionNameInvalid        = errSSOConnectionNameInvalid
	ErrSSOConnectionNotHeld            = errSSOConnectionNotHeld
)
