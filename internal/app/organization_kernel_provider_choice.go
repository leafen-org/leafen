package app

// What an organization's SSO uses of the choice a sign-in offers when the
// address it proved is held unproven (auth_provider_choice.go), and what
// SCIM, which has no one to ask, does instead.
const (
	AuthProviderChoicesTable                = authProviderChoicesTable
	AuthProviderChoiceAccount               = authProviderChoiceAccount
	AuthProviderChoiceNewAccount            = authProviderChoiceNewAccount
	ErrorCodeAuthProviderChoiceOtherAccount = errorCodeAuthProviderChoiceOtherAccount
)

var (
	ErrAddressHeldUnproven            = errAddressHeldUnproven
	ErrAuthProviderChoiceOtherAccount = errAuthProviderChoiceOtherAccount
	ErrAuthProviderExchangeInvalid    = errAuthProviderExchangeInvalid
	OfferAuthProviderChoice           = offerAuthProviderChoice
	WaitingAuthProviderChoice         = waitingAuthProviderChoice
	TakeHeldAccount                   = takeHeldAccount
	FreeAddressForNewAccount          = freeAddressForNewAccount
	ReleaseUnprovenAddress            = releaseUnprovenAddress
	UserKeyOf                         = userKeyOf
)

// AnswerAuthProviderChoice is what a sign-in waiting on its person's choice
// answers.
func AnswerAuthProviderChoice(choice AuthProviderChoice) any { return choice.answer() }
