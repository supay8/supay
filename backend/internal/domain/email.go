package domain

// EmailMessage is independent of SMTP, Azure and the invoice delivery queue.
type EmailMessage struct {
	To          string
	Subject     string
	Text        string
	HTML        string
	Attachments []EmailAttachment
}

type EmailAttachment struct {
	Filename    string
	ContentType string
	Data        []byte
}
