package applisting

import "regexp"

// The form of the license both kinds of apps' manifests name their source's
// license in: an SPDX expression — MIT, Apache-2.0, (MIT OR
// GPL-3.0-or-later) — or LicenseRef-<name> for a license of the maker's
// own, commercial ones too. Leafen's list of apps takes an app under any
// license, so long as its source is public for the review to read, and names
// it so in each server's lists. An app on the app platform with a license in
// another form isn't installed; a page plugin with one is, as plugins made
// before the rule are, and its validate, build and publish say so, and
// Leafen's list takes it only once it is in this form.

// licenseForm is an SPDX expression or a LicenseRef-<name>, at most 100 characters.
var licenseForm = regexp.MustCompile(`^[A-Za-z0-9(][A-Za-z0-9.+\-() ]{0,99}$`)

// LicenseRule says the form a license is written in, for a manifest that isn't.
const LicenseRule = "license must be an SPDX expression, such as MIT or Apache-2.0, or LicenseRef-<name> for a license of your own"

// licenseExpression is an SPDX expression as it is written: one license, or
// several joined by AND, OR and WITH, in brackets where it takes them.
var licenseExpression = regexp.MustCompile(`^\(*[A-Za-z0-9.+-]+\)*( +(?i:and|or|with) +\(*[A-Za-z0-9.+-]+\)*)*$`)

// LicenseDoubt is LicenseRule for a license that has the form one is stored
// in and reads as words rather than an expression, such as "MIT license":
// taken, and said to who makes it; else LicenseProblem's answer.
func LicenseDoubt(license string) string {
	if problem := LicenseProblem(license); problem != "" || license == "" || licenseExpression.MatchString(license) {
		return problem
	}
	return LicenseRule
}

// LicenseProblem is what is wrong with a manifest's license: LicenseRule
// for one in another form, "" for one in it or none named.
func LicenseProblem(license string) string {
	if license == "" || licenseForm.MatchString(license) {
		return ""
	}
	return LicenseRule
}
