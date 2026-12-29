package common

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"mime"
	"mime/multipart"
	"net"
	"net/mail"
	"net/textproto"
	"strings"
	"time"
)

type InvoiceMail struct {
	To, CC, Subject, HTML string
	PDF, Logo             []byte
}

func ValidInvoiceMailbox(value string) bool {
	addr, err := mail.ParseAddress(value)
	return err == nil && addr.Address == value && !strings.ContainsAny(value, "\r\n\x00")
}

// Never switch providers or retry on an ambiguous acknowledgement.
func SendInvoiceMail(m InvoiceMail) string {
	if !ValidInvoiceMailbox(m.To) || (m.CC != "" && !ValidInvoiceMailbox(m.CC)) || strings.ContainsAny(m.Subject, "\r\n\x00") || len(m.PDF) == 0 {
		return "failed"
	}
	OptionMapRWMutex.RLock()
	provider, key, from, name := OptionMap["EmailProvider"], OptionMap["ResendApiKey"], OptionMap["ResendFrom"], SystemName
	OptionMapRWMutex.RUnlock()
	if provider == "resend" {
		if ValidateResendConfiguration(key, from) != nil {
			return "failed"
		}
		fields := map[string]any{"from": from, "to": []string{m.To}, "subject": m.Subject, "html": m.HTML,
			"attachments": []map[string]any{
				{"filename": "invoice.pdf", "content": base64.StdEncoding.EncodeToString(m.PDF), "content_type": "application/pdf"},
				{"filename": "logo.png", "content": base64.StdEncoding.EncodeToString(m.Logo), "content_type": "image/png", "content_id": "invoice-logo"},
			}}
		if m.CC != "" {
			fields["cc"] = []string{m.CC}
		}
		payload, err := Marshal(fields)
		if err != nil {
			return "failed"
		}
		status, _ := postResendNotice(key, payload)
		switch status {
		case "accepted":
			return "sent"
		case "uncertain":
			return "uncertain"
		default:
			return "failed"
		}
	}
	if provider != "" && provider != "smtp" {
		return "failed"
	}
	s := smtpSettingsSnapshot()
	if s.from == "" {
		s.from = s.username
	}
	if s.server == "" || !ValidInvoiceMailbox(s.from) || strings.ContainsAny(name, "\r\n\x00") {
		return "failed"
	}
	data, err := m.smtpMessage(mail.Address{Name: name, Address: s.from})
	if err != nil {
		return "failed"
	}
	client, err := s.newClient(net.JoinHostPort(s.server, fmt.Sprint(s.port)))
	if err != nil {
		return "failed"
	}
	defer client.Close()
	if s.username != "" && s.password != "" {
		if client.Auth(&smtpAutoAuth{smtpSettings: s}) != nil {
			return "failed"
		}
	}
	if client.Mail(s.from) != nil || client.Rcpt(m.To) != nil || (m.CC != "" && client.Rcpt(m.CC) != nil) {
		return "failed"
	}
	w, err := client.Data()
	if err != nil {
		return "failed"
	}
	if _, err = w.Write(data); err != nil {
		return "uncertain"
	}
	if err = w.Close(); err != nil {
		status, _ := noticeSMTPFailure(err, true)
		if status == "uncertain" {
			return status
		}
		return "failed"
	}
	_ = client.Quit()
	return "sent"
}

func (m InvoiceMail) smtpMessage(from mail.Address) ([]byte, error) {
	id, err := generateMessageID(from.Address)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	mixed := multipart.NewWriter(&buf)
	fmt.Fprintf(&buf, "From: %s\r\nTo: %s\r\n", from.String(), m.To)
	if m.CC != "" {
		fmt.Fprintf(&buf, "Cc: %s\r\n", m.CC)
	}
	fmt.Fprintf(&buf, "Subject: %s\r\nDate: %s\r\nMessage-ID: %s\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=%q\r\n\r\n", mime.BEncoding.Encode("UTF-8", m.Subject), time.Now().Format(time.RFC1123Z), id, mixed.Boundary())

	var body bytes.Buffer
	related := multipart.NewWriter(&body)
	if err = invoicePart(related, "text/html; charset=utf-8", "", []byte(m.HTML)); err != nil {
		return nil, err
	}
	if err = invoicePart(related, "image/png", "inline", m.Logo); err != nil {
		return nil, err
	}
	if err = related.Close(); err != nil {
		return nil, err
	}
	html, err := mixed.CreatePart(textproto.MIMEHeader{"Content-Type": {fmt.Sprintf("multipart/related; boundary=%q", related.Boundary())}})
	if err != nil {
		return nil, err
	}
	if _, err = body.WriteTo(html); err != nil {
		return nil, err
	}
	if err = invoicePart(mixed, "application/pdf", "attachment; filename=invoice.pdf", m.PDF); err != nil {
		return nil, err
	}
	if err = mixed.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func invoicePart(w *multipart.Writer, kind, disposition string, data []byte) error {
	h := textproto.MIMEHeader{"Content-Type": {kind}, "Content-Transfer-Encoding": {"base64"}}
	if disposition != "" {
		h.Set("Content-Disposition", disposition)
	}
	if disposition == "inline" {
		h.Set("Content-ID", "<invoice-logo>")
	}
	part, err := w.CreatePart(h)
	if err != nil {
		return err
	}
	encoded := base64.StdEncoding.EncodeToString(data)
	for len(encoded) > 0 {
		n := min(76, len(encoded))
		if _, err = fmt.Fprintf(part, "%s\r\n", encoded[:n]); err != nil {
			return err
		}
		encoded = encoded[n:]
	}
	return nil
}
