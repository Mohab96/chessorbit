// Package email sends transactional mail through a free HTTPS API (Brevo or
// Resend) or, in development, logs the full message to the API log.
package email

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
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
	provider string
	apiKey   string
	from     string
	fromName string
	http     *http.Client
}

func New(cfg *config.Config) *Client {
	return &Client{
		provider: cfg.EmailProvider,
		apiKey:   cfg.EmailAPIKey,
		from:     cfg.EmailFrom,
		fromName: cfg.EmailFromName,
		http:     &http.Client{Timeout: 15 * time.Second},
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
	default:
		log.Printf("[email:log] to=%s subject=%q\n%s", msg.To, msg.Subject, msg.Text)
		return fmt.Sprintf("log-%d", time.Now().UnixNano()), nil
	}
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
