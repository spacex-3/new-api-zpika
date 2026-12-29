package common

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	ntlmssp "github.com/Azure/go-ntlmssp"
	"html"
	"io"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"slices"
	"strings"
	"time"
)

// SendNoticeEmail is a bounded, single-recipient transport for administrative
// broadcasts. Existing verification/password-reset delivery is unchanged.
// Only explicit temporary rejection is retryable after DATA/HTTP submission.
func SendNoticeEmail(subject, receiver, body string) (string, string) {
	address, err := mail.ParseAddress(receiver)
	if err != nil || address.Address != receiver || strings.ContainsAny(receiver+subject, "\r\n\x00") {
		return "failed", "Invalid email address"
	}
	content := "<div style=\"white-space:pre-wrap\">" + html.EscapeString(body) + "</div>"
	OptionMapRWMutex.RLock()
	provider, key, from := OptionMap["EmailProvider"], OptionMap["ResendApiKey"], OptionMap["ResendFrom"]
	host, port, account, password, sender := SMTPServer, SMTPPort, SMTPAccount, SMTPToken, SMTPFrom
	ssl, startTLS := SMTPSSLEnabled, SMTPStartTLSEnabled
	tlsConfig := &tls.Config{ServerName: host, InsecureSkipVerify: SMTPInsecureSkipVerify} // #nosec G402 -- existing administrator setting.
	auth := &noticeSMTPAuth{smtpAutoAuth: smtpAutoAuth{smtpSettings: smtpSettings{username: account, password: password, server: host}}, host: host, forceLogin: SMTPForceAuthLogin, preferLogin: isOutlookServer(account) || slices.Contains(EmailLoginAuthServerList, host)}
	OptionMapRWMutex.RUnlock()
	if provider == "resend" {
		return sendResendNotice(key, from, subject, receiver, content)
	}
	if provider != "" && provider != "smtp" {
		return "failed", "Email provider is not configured"
	}
	from = sender
	if from == "" {
		from = account
	}
	if _, err = mail.ParseAddress(from); err != nil || host == "" || strings.ContainsAny(from, "\r\n\x00") {
		return "failed", "SMTP server is not configured"
	}
	deadline := time.Now().Add(20 * time.Second)
	dialer := &net.Dialer{Timeout: 10 * time.Second, Deadline: deadline}
	addr := net.JoinHostPort(host, fmt.Sprint(port))
	var conn net.Conn
	if ssl || (port == 465 && !startTLS) {
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, tlsConfig)
	} else {
		conn, err = dialer.Dial("tcp", addr)
	}
	if err != nil {
		return "retry", "SMTP connection failed"
	}
	defer conn.Close()
	if err = conn.SetDeadline(deadline); err != nil {
		return "failed", "SMTP timeout setup failed"
	}
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return "retry", "SMTP connection failed"
	}
	defer client.Close()
	if startTLS && !ssl {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return "failed", "SMTP server does not support STARTTLS"
		}
		if err = client.StartTLS(tlsConfig); err != nil {
			return "failed", "SMTP TLS negotiation failed"
		}
	}
	if account != "" && password != "" {
		if err = client.Auth(auth); err != nil {
			return "failed", "SMTP authentication failed"
		}
	}
	if err = client.Mail(from); err != nil {
		return noticeSMTPFailure(err, false)
	}
	if err = client.Rcpt(receiver); err != nil {
		return noticeSMTPFailure(err, false)
	}
	writer, err := client.Data()
	if err != nil {
		return noticeSMTPFailure(err, false)
	}
	encoded := base64.StdEncoding.EncodeToString([]byte(subject))
	message := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: =?UTF-8?B?%s?=\r\nMIME-Version: 1.0\r\nContent-Type: text/html; charset=UTF-8\r\nDate: %s\r\nMessage-ID: <%s@%s>\r\n\r\n%s\r\n", from, receiver, encoded, time.Now().Format(time.RFC1123Z), GetRandomString(32), host, content)
	if _, err = io.WriteString(writer, message); err != nil {
		return "uncertain", "SMTP connection interrupted during delivery"
	}
	if err = writer.Close(); err != nil {
		return noticeSMTPFailure(err, true)
	}
	// A successful final DATA response means accepted even if QUIT fails.
	_ = client.Quit()
	return "accepted", ""
}
func noticeSMTPFailure(err error, submitted bool) (string, string) {
	if e, ok := err.(*textproto.Error); ok {
		status := "failed"
		if e.Code >= 400 && e.Code < 500 {
			status = "retry"
		}
		return status, fmt.Sprintf("SMTP %d", e.Code)
	}
	if submitted {
		return "uncertain", "SMTP acceptance is unknown"
	}
	return "retry", "SMTP connection failed"
}
func sendResendNotice(key, from, subject, receiver, content string) (string, string) {
	if ValidateResendConfiguration(key, from) != nil {
		return "failed", "Resend configuration is invalid"
	}
	payload, err := Marshal(map[string]any{"from": from, "to": []string{receiver}, "subject": subject, "html": content})
	if err != nil {
		return "failed", "Invalid parameters"
	}
	return postResendNotice(key, payload)
}

func postResendNotice(key string, payload []byte) (string, string) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.resend.com/emails", bytes.NewReader(payload))
	if err != nil {
		return "failed", "Invalid parameters"
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(key))
	req.Header.Set("Content-Type", "application/json")
	resp, err := resendEmailClient.Do(req)
	if err != nil {
		return "uncertain", "Resend acceptance is unknown"
	}
	defer resp.Body.Close()
	if resp.StatusCode == 429 {
		return "retry", "Resend rate limit"
	}
	if resp.StatusCode >= 500 {
		return "uncertain", fmt.Sprintf("Resend HTTP %d", resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "failed", fmt.Sprintf("Resend HTTP %d", resp.StatusCode)
	}
	var result struct {
		ID string `json:"id"`
	}
	if DecodeJson(io.LimitReader(resp.Body, 4096), &result) != nil || result.ID == "" {
		return "uncertain", "Resend acceptance is unknown"
	}
	return "accepted", ""
}

// Snapshot authentication settings for this delivery without changing the
// existing verification-mail authentication path.
type noticeSMTPAuth struct {
	smtpAutoAuth
	host                    string
	forceLogin, preferLogin bool
}

func (a *noticeSMTPAuth) Start(server *smtp.ServerInfo) (string, []byte, error) {
	if a.forceLogin || (a.preferLogin && !(server != nil && len(server.Auth) == 1 && smtpServerSupportsAuth(server, "NTLM"))) {
		a.mech = "LOGIN"
		return "LOGIN", []byte{}, nil
	}
	switch {
	case smtpServerSupportsAuth(server, "PLAIN"):
		a.mech = "PLAIN"
		return smtp.PlainAuth("", a.username, a.password, a.host).Start(server)
	case smtpServerSupportsAuth(server, "LOGIN"):
		a.mech = "LOGIN"
		return "LOGIN", []byte{}, nil
	case smtpServerSupportsAuth(server, "NTLM"):
		a.mech = "NTLM"
		data, err := ntlmssp.NewNegotiateMessage("", "")
		return "NTLM", data, err
	default:
		a.mech = "PLAIN"
		return smtp.PlainAuth("", a.username, a.password, a.host).Start(server)
	}
}
