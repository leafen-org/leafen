package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/sdk/app/go/leafen"
)

// A copy of what the person sent, in their Sent folder on the organization's
// mail server, as their other mail programs leave one: sending over SMTP
// leaves none there. The copy is the message as it went, marked read (IMAP
// APPEND, RFC 3501 6.3.11). Gmail keeps one itself — at Google's addresses,
// or a server that says it is Gmail (X-GM-EXT-1) — and so does a server
// already holding the message, so nothing goes in twice. The Sent folder is
// the one marked for sent mail (RFC 6154), else one named so. Its From is
// the person's address, which Leafen fills and measures for the literal's
// length; a copy that can't go in leaves the mail sent.

// errNotKept says the mail went but no copy could be kept in Sent.
var errNotKept = errors.New("sent, no copy in Sent")

// The names a Sent folder goes by on a server that doesn't mark it.
var sentNames = []string{"sent", "sent items", "sent messages", "sent mail", "보낸편지함", "보낸 편지함", "보낸메일함", "보낸 메일함"}

// measurer is a connection that can say how long a write comes to once
// Leafen fills it.
type measurer interface {
	Measure(data []byte) (int, bool)
}

// keepSent puts a copy of the sent message in the person's Sent folder,
// unless the server keeps one itself, done by a time: the run has ten
// seconds, and a send that ran out of them would read as not sent.
func keepSent(server mailServer, sent sentMessage, by time.Time) error {
	if server == gmailServer {
		return nil
	}
	if time.Until(by) < 2*time.Second {
		return notKept(errors.New("no time left after sending"))
	}
	client, err := signInBy(server, by)
	if err != nil {
		return notKept(err)
	}
	defer client.logout()
	answers, err := client.command("CAPABILITY")
	if err != nil {
		return notKept(err)
	}
	for _, answer := range answers {
		if len(answer.values) > 0 && strings.EqualFold(answer.values[0].text, "CAPABILITY") &&
			slices.ContainsFunc(answer.values[1:], func(each value) bool { return strings.EqualFold(each.text, "X-GM-EXT-1") }) {
			return nil
		}
	}
	listed, err := client.command(`LIST "" "*"`)
	if err != nil {
		return notKept(err)
	}
	folders, _ := listedFolders(listed)
	name := sentFolder(folders)
	if name == "" {
		return notKept(errors.New("no Sent folder"))
	}
	argument, err := mailboxArgument(name)
	if err != nil {
		return notKept(err)
	}
	if client.holds(argument, headerValue(sent.headers, "Message-ID")) {
		return nil
	}
	if err := client.appendMessage(argument, sent); err != nil {
		return notKept(err)
	}
	return nil
}

func notKept(err error) error {
	leafen.Log("mail: no copy kept in Sent: " + err.Error())
	return errNotKept
}

// sentFolder is the folder marked for sent mail, else the first named so.
func sentFolder(listed []listedFolder) string {
	for _, each := range listed {
		if each.role == "sent" {
			return each.id
		}
	}
	for _, each := range listed {
		if each.role == "" && slices.Contains(sentNames, strings.ToLower(each.parts[len(each.parts)-1])) {
			return each.id
		}
	}
	return ""
}

// holds says the folder already has the message of this Message-ID — one
// the server kept as it went out.
func (c *imapClient) holds(argument, id string) bool {
	if id == "" || strings.ContainsAny(id, "\"\\\r\n") {
		return false
	}
	if _, err := c.command("EXAMINE " + argument); err != nil {
		return false
	}
	answers, err := c.command(`UID SEARCH HEADER Message-ID "` + id + `"`)
	if err != nil {
		return false
	}
	for _, answer := range answers {
		if len(answer.values) > 1 && strings.EqualFold(answer.values[0].text, "SEARCH") {
			return true
		}
	}
	return false
}

// appendMessage adds the message to the folder, marked read: its length
// first, the headers as Leafen measures them filled, then the message.
func (c *imapClient) appendMessage(argument string, sent sentMessage) error {
	size, ok := len(sent.headers), true
	if strings.Contains(sent.headers, "{{") {
		measuring, can := c.r.w.(measurer)
		if !can {
			return errors.New("the connection can't measure")
		}
		if size, ok = measuring.Measure([]byte(sent.headers)); !ok {
			return errors.New("Leafen can't measure a write")
		}
	}
	for _, chunk := range sent.chunks {
		size += len(chunk)
	}
	c.tag++
	tag := fmt.Sprintf("a%d", c.tag)
	if err := c.r.w.Write([]byte(fmt.Sprintf("%s APPEND %s (\\Seen) {%d}\r\n", tag, argument, size))); err != nil {
		return failure(err)
	}
	if err := c.until(tag, true); err != nil {
		return err
	}
	parts := append(append([]string{sent.headers}, sent.chunks...), "\r\n")
	for _, part := range parts {
		if part == "" {
			continue
		}
		if err := c.r.w.Write([]byte(part)); err != nil {
			return failure(err)
		}
	}
	return c.until(tag, false)
}

// until reads to the server's go-ahead for a literal, or to the command's
// own answer.
func (c *imapClient) until(tag string, goAhead bool) error {
	for {
		answer, err := c.read()
		if err != nil {
			return err
		}
		if goAhead && answer.tag == "+" {
			return nil
		}
		if answer.tag == tag {
			if answer.status != "OK" || goAhead {
				return &imapRefusal{status: answer.status, text: answer.text}
			}
			return nil
		}
	}
}

// headerValue is a header's value in the message's headers.
func headerValue(headers, name string) string {
	for _, line := range strings.Split(headers, "\r\n") {
		if found, ok := strings.CutPrefix(line, name+": "); ok {
			return found
		}
	}
	return ""
}
