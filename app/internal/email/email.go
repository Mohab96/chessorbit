// Package email sends transactional mail through API or SMTP providers, or
// logs the full message to the API log in development.
package email

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/smtp"
	"net/textproto"
	"strings"
	"time"

	"postmortem/internal/config"
)

type Message struct {
	To      string
	Subject string
	Text    string
	HTML    string
}

type Sender interface {
	Name() string
	Send(ctx context.Context, msg Message) (string, error)
}

type Client struct {
	provider     string
	apiKey       string
	from         string
	fromName     string
	smtpHost     string
	smtpPort     string
	smtpUser     string
	smtpPass     string
	smtpFrom     string
	smtpFromName string
	http         *http.Client
}

func New(cfg *config.Config) *Client {
	return &Client{
		provider:     cfg.EmailProvider,
		apiKey:       cfg.EmailAPIKey,
		from:         cfg.EmailFrom,
		fromName:     cfg.EmailFromName,
		smtpHost:     cfg.SMTPHost,
		smtpPort:     cfg.SMTPPort,
		smtpUser:     cfg.SMTPUsername,
		smtpPass:     cfg.SMTPPassword,
		smtpFrom:     cfg.SMTPFrom,
		smtpFromName: cfg.SMTPFromName,
		http:         &http.Client{Timeout: 15 * time.Second},
	}
}

func (c *Client) Name() string { return c.provider }

func (c *Client) Send(ctx context.Context, msg Message) (string, error) {
	if msg.To == "" {
		return "", fmt.Errorf("email: missing recipient")
	}
	switch c.provider {
	case "brevo":
		return c.sendBrevo(ctx, msg)
	case "resend":
		return c.sendResend(ctx, msg)
	case "gmail":
		return c.sendGmailSMTP(ctx, msg)
	default:
		log.Printf("[email:log] to=%s subject=%q\n%s", msg.To, msg.Subject, msg.Text)
		return fmt.Sprintf("log-%d", time.Now().UnixNano()), nil
	}
}

func (c *Client) sendGmailSMTP(ctx context.Context, msg Message) (string, error) {
	from, ok := smtpAddress(c.smtpFrom)
	if !ok {
		return "", fmt.Errorf("gmail smtp: invalid sender address")
	}
	to, ok := smtpAddress(msg.To)
	if !ok {
		return "", fmt.Errorf("gmail smtp: invalid recipient address")
	}
	conn, err := (&net.Dialer{Timeout: 15 * time.Second}).DialContext(ctx, "tcp", net.JoinHostPort(c.smtpHost, c.smtpPort))
	if err != nil {
		return "", fmt.Errorf("gmail smtp: connect: %w", err)
	}
	closed := make(chan struct{})
	defer close(closed)
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-closed:
		}
	}()
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	}
	client, err := smtp.NewClient(conn, c.smtpHost)
	if err != nil {
		return "", fmt.Errorf("gmail smtp: initialize: %w", err)
	}
	defer client.Close()
	if ok, _ := client.Extension("STARTTLS"); !ok {
		return "", fmt.Errorf("gmail smtp: server does not support STARTTLS")
	}
	if err := client.StartTLS(&tls.Config{ServerName: c.smtpHost, MinVersion: tls.VersionTLS12}); err != nil {
		return "", fmt.Errorf("gmail smtp: start TLS: %w", err)
	}
	if err := client.Auth(smtp.PlainAuth("", c.smtpUser, c.smtpPass, c.smtpHost)); err != nil {
		return "", fmt.Errorf("gmail smtp: authentication failed: %w", err)
	}
	if err := client.Mail(from); err != nil {
		return "", fmt.Errorf("gmail smtp: sender rejected: %w", err)
	}
	if err := client.Rcpt(to); err != nil {
		return "", fmt.Errorf("gmail smtp: recipient rejected: %w", err)
	}
	data, err := client.Data()
	if err != nil {
		return "", fmt.Errorf("gmail smtp: begin message: %w", err)
	}
	if _, err := io.WriteString(data, gmailMIMEMessage(from, to, c.smtpFromName, msg)); err != nil {
		_ = data.Close()
		return "", fmt.Errorf("gmail smtp: write message: %w", err)
	}
	if err := data.Close(); err != nil {
		return "", fmt.Errorf("gmail smtp: send message: %w", err)
	}
	return fmt.Sprintf("gmail-%d", time.Now().UnixNano()), nil
}

func gmailMIMEMessage(from, to, fromName string, msg Message) string {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	fromHeader := "<" + from + ">"
	if cleanHeader(fromName) != "" {
		fromHeader = mime.QEncoding.Encode("UTF-8", cleanHeader(fromName)) + " <" + from + ">"
	}
	_, _ = fmt.Fprintf(&body, "From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: multipart/alternative; boundary=%q\r\n\r\n",
		fromHeader, to, mime.QEncoding.Encode("UTF-8", cleanHeader(msg.Subject)), writer.Boundary())
	for _, part := range []struct{ contentType, value string }{
		{"text/plain; charset=UTF-8", msg.Text},
		{"text/html; charset=UTF-8", msg.HTML},
	} {
		if part.value == "" {
			continue
		}
		header := make(textproto.MIMEHeader)
		header.Set("Content-Type", part.contentType)
		header.Set("Content-Transfer-Encoding", "quoted-printable")
		section, err := writer.CreatePart(header)
		if err == nil {
			encoded := quotedprintable.NewWriter(section)
			_, _ = io.WriteString(encoded, part.value)
			_ = encoded.Close()
		}
	}
	_ = writer.Close()
	return body.String()
}

func cleanHeader(value string) string {
	return strings.NewReplacer("\r", " ", "\n", " ").Replace(value)
}

func smtpAddress(value string) (string, bool) {
	if value == "" || strings.ContainsAny(value, " \t\r\n<>\"(),:;[]") || strings.Count(value, "@") != 1 {
		return "", false
	}
	local, domain, found := strings.Cut(value, "@")
	return value, found && local != "" && domain != "" && !strings.HasPrefix(domain, ".") && !strings.HasSuffix(domain, ".")
}

func (c *Client) sendBrevo(ctx context.Context, msg Message) (string, error) {
	body, err := json.Marshal(map[string]any{
		"sender":      map[string]string{"name": c.fromName, "email": c.from},
		"to":          []map[string]string{{"email": msg.To}},
		"subject":     msg.Subject,
		"textContent": msg.Text,
		"htmlContent": msg.HTML,
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://api.brevo.com/v3/smtp/email", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("api-key", c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	payload, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return "", fmt.Errorf("brevo: HTTP %d: %s", res.StatusCode, strings.TrimSpace(string(payload)))
	}
	var out struct {
		MessageID string `json:"messageId"`
	}
	_ = json.Unmarshal(payload, &out)
	return out.MessageID, nil
}

func (c *Client) sendResend(ctx context.Context, msg Message) (string, error) {
	body, err := json.Marshal(map[string]any{
		"from":    fmt.Sprintf("%s <%s>", c.fromName, c.from),
		"to":      []string{msg.To},
		"subject": msg.Subject,
		"text":    msg.Text,
		"html":    msg.HTML,
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://api.resend.com/emails", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	payload, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return "", fmt.Errorf("resend: HTTP %d: %s", res.StatusCode, strings.TrimSpace(string(payload)))
	}
	var out struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(payload, &out)
	return out.ID, nil
}
