package app

import (
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A server that holds Leafen's commercial license (commercial_license.go)
// reports problems privately too: by mail to the address its license names,
// with the license number, besides a public issue. One posted as a public
// issue counts the same once its link and the number are mailed there.
// Company data never goes into a public issue: it goes by mail. A server
// without a license that holds today hears nothing of this.

type bugReportLicensedPath struct {
	Number   string `json:"number"`
	Licensee string `json:"licensee"`
	// The address the license names for private reports, and a subject
	// that carries the number.
	Mail    string `json:"mail"`
	Subject string `json:"subject"`
	Note    string `json:"note"`
}

// bugReportLicensed is the private path for a report, where the server's
// license holds today; nil otherwise, or when it can't be read.
func bugReportLicensed(app core.App, title string) *bugReportLicensedPath {
	answer, err := readCommercialLicenseAnswer(app, false)
	// dropped read: words only; unread, the report goes the public way alone
	if err != nil || !answer.Held || answer.License == nil {
		return nil
	}
	subject := "Leafen license " + answer.License.Number
	if title = strings.TrimSpace(title); title != "" {
		subject += ": " + title
	}
	return &bugReportLicensedPath{
		Number: answer.License.Number, Licensee: answer.License.Licensee, Mail: answer.License.Support, Subject: subject,
		Note: "The first reply comes within 24 hours on Korean business days; a public issue counts the same once its link and the license number are mailed.",
	}
}
