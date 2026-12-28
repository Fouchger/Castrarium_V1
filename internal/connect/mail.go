package connect

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/smtp"
	"net/url"
	"strconv"
	"strings"
)

// The encryption choices of the Email connection.
const (
	encryptPreferred = 0
	encryptAlways    = 1
	encryptNever     = 2
)

func sendEmail(ctx context.Context, s Settings, e Event) error {
	to, cc, bcc := s.List("to"), s.List("cc"), s.List("bcc")
	all := append(append(append([]string{}, to...), cc...), bcc...)
	if len(all) == 0 {
		return errors.New("a recipient is required")
	}
	from := s.Str("from")
	for _, address := range append(all, from) {
		if strings.ContainsAny(address, "\r\n") {
			return errors.New("an email address holds a line break")
		}
	}
	host, port := s.Str("server"), s.Int("port")
	address := net.JoinHostPort(host, strconv.Itoa(port))
	encryption := s.Int("useEncryption")
	dialer := &net.Dialer{}
	var conn net.Conn
	var err error
	if port == 465 && encryption != encryptNever {
		conn, err = (&tls.Dialer{NetDialer: dialer, Config: &tls.Config{ServerName: host}}).DialContext(ctx, "tcp", address)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", address)
	}
	if err != nil {
		return fmt.Errorf("unable to connect to %s: %w", address, err)
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		conn.Close()
		return err
	}
	defer client.Close()
	if port != 465 && encryption != encryptNever {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(&tls.Config{ServerName: host}); err != nil {
				return err
			}
		} else if encryption == encryptAlways {
			return errors.New("the server does not offer encryption")
		}
	}
	if user := s.Str("username"); user != "" {
		// PlainAuth refuses to send a password unencrypted to another host.
		if err := client.Auth(smtp.PlainAuth("", user, s.Str("password"), host)); err != nil {
			return err
		}
	}
	if err := client.Mail(from); err != nil {
		return err
	}
	for _, recipient := range all {
		if err := client.Rcpt(recipient); err != nil {
			return err
		}
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	message := "From: " + from + "\r\nTo: " + strings.Join(to, ", ") + "\r\n"
	if len(cc) > 0 {
		message += "Cc: " + strings.Join(cc, ", ") + "\r\n"
	}
	message += "Subject: " + mime.QEncoding.Encode("utf-8", e.BrandedTitle()) +
		"\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n" + e.Message + "\r\n"
	if _, err := w.Write([]byte(message)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return client.Quit()
}

func sendMailgun(ctx context.Context, s Settings, e Event) error {
	base := "https://api.mailgun.net/v3"
	if s.Bool("useEuEndpoint") {
		base = "https://api.eu.mailgun.net/v3"
	}
	form := url.Values{"from": {s.Str("from")}, "to": s.List("recipients"), "subject": {e.BrandedTitle()}, "text": {e.Message}}
	return send(ctx, request{url: base + "/" + url.PathEscape(s.Str("senderDomain")) + "/messages", form: form, user: "api", pass: s.Str("apiKey")})
}

func sendSendGrid(ctx context.Context, s Settings, e Event) error {
	to := []map[string]string{}
	for _, r := range s.List("recipients") {
		to = append(to, map[string]string{"email": r})
	}
	return send(ctx, request{
		url:     "https://api.sendgrid.com/v3/mail/send",
		headers: map[string]string{"Authorization": "Bearer " + s.Str("apiKey")},
		json: map[string]any{
			"from":             map[string]string{"email": s.Str("from")},
			"content":          []any{map[string]string{"type": "text/plain", "value": e.Message}},
			"personalizations": []any{map[string]any{"subject": e.BrandedTitle(), "to": to}},
		},
	})
}

func init() {
	register(Provider{Implementation: "Email", Name: "Email", Link: "https://en.wikipedia.org/wiki/Email", send: sendEmail, Fields: []Field{
		{Name: "server", Label: "Server", Type: "text", Required: true, Help: "Hostname or IP of Email server"},
		{Name: "port", Label: "Port", Type: "number", Required: true, Default: 587},
		{Name: "useEncryption", Label: "Use Encryption", Type: "select", Options: priorities([]int{encryptPreferred, encryptAlways, encryptNever}, "Preferred", "Always", "Never"), Default: encryptPreferred, Help: "Whether to prefer using encryption if configured on the server, to always use encryption via SSL (Port 465 only) or StartTLS (any other port) or to never use encryption"},
		{Name: "username", Label: "Username", Type: "text"},
		{Name: "password", Label: "Password", Type: "password", Secret: true},
		{Name: "from", Label: "From Address", Type: "text", Required: true},
		{Name: "to", Label: "Recipient Address(es)", Type: "tags", Required: true, Help: "Comma separated list of email recipients"},
		{Name: "cc", Label: "CC Address(es)", Type: "tags", Advanced: true, Help: "Comma separated list of email cc recipients"},
		{Name: "bcc", Label: "BCC Address(es)", Type: "tags", Advanced: true, Help: "Comma separated list of email bcc recipients"},
	}})
	register(Provider{Implementation: "Mailgun", Name: "Mailgun", Link: "https://mailgun.com", send: sendMailgun, Fields: []Field{
		{Name: "apiKey", Label: "API Key", Type: "password", Secret: true, Required: true, Help: "The API key generated from MailGun"},
		{Name: "useEuEndpoint", Label: "Use EU Endpoint", Type: "checkbox", Help: "Enable to use the EU MailGun endpoint"},
		{Name: "from", Label: "From Address", Type: "text", Required: true},
		{Name: "senderDomain", Label: "Sender Domain", Type: "text", Required: true},
		{Name: "recipients", Label: "Recipient Address(es)", Type: "tags", Required: true},
	}})
	register(Provider{Implementation: "SendGrid", Name: "SendGrid", Link: "https://sendgrid.com/", send: sendSendGrid, Fields: []Field{
		{Name: "apiKey", Label: "API Key", Type: "password", Secret: true, Required: true, Help: "The API Key generated by SendGrid", HelpLink: "https://sendgrid.com/docs/ui/account-and-settings/api-keys/#creating-an-api-key"},
		{Name: "from", Label: "From Address", Type: "text", Required: true},
		{Name: "recipients", Label: "Recipient Address(es)", Type: "tags", Required: true},
	}})
}
