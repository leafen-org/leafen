package delivery

// An invitation mail to an address says the way in: its link, at the address
// others open the server at (Server.LinkOrigin), with a button to it. A server
// with no such address — one only its own computer opens, or none set — can't
// say where it is: its invitation goes all the same, with no link and no
// button, its words saying the one who invited them can, and whoever invited
// them has the link to hand on. The documents', the messenger's and the
// drive's invitations go so alike, by the two below.

// InvitationLinkLine is the line of an invitation mail's words that says the
// way in: its whole link, or, where there is none, that the one who invited
// them knows the server's address.
func InvitationLinkLine(language, link string) string {
	if link != "" {
		return link + "\r\n"
	}
	if language == Korean {
		return "이 서버의 주소는 초대한 분께 물어보세요.\r\n"
	}
	return "Ask the person who invited you for this server’s address.\r\n"
}

// InvitationWay is an invitation mail's way in for a link the server made (a
// path of its own) and the address others open it at: the line of its words
// (InvitationLinkLine) and its button labelled label — neither link nor
// button where origin is "".
func InvitationWay(language, origin, link, label string) (string, MailAction) {
	if origin == "" || link == "" {
		return InvitationLinkLine(language, ""), MailAction{}
	}
	return InvitationLinkLine(language, origin+link), MailAction{Label: label, URL: origin + link}
}
