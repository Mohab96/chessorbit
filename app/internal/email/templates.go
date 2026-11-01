package email

import (
	"fmt"
	"html"
	"strings"
)

func layout(brand, title, body string) string {
	return `<!doctype html><html><body style="margin:0;background:#020617;font-family:-apple-system,Segoe UI,Roboto,Helvetica,Arial,sans-serif;color:#e2e8f0">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="background:#020617;padding:24px 12px">
<tr><td align="center">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:560px;background:#0f172a;border:1px solid #1e293b;border-radius:14px;overflow:hidden">
<tr><td style="padding:22px 26px 6px">
<div style="font-size:13px;letter-spacing:.08em;text-transform:uppercase;color:#34d399;font-weight:700">` + html.EscapeString(brand) + `</div>
<h1 style="margin:10px 0 0;font-size:22px;line-height:1.25;color:#f8fafc">` + html.EscapeString(title) + `</h1>
</td></tr>
<tr><td style="padding:10px 26px 26px;font-size:15px;line-height:1.65;color:#cbd5e1">` + body + `</td></tr>
<tr><td style="padding:14px 26px;border-top:1px solid #1e293b;font-size:12px;color:#64748b">
You are receiving this because of an action on your ` + html.EscapeString(brand) + ` account.
</td></tr>
</table>
</td></tr></table></body></html>`
}

func button(link, label string) string {
	return `<p style="margin:22px 0"><a href="` + html.EscapeString(link) + `" style="display:inline-block;background:#10b981;color:#020617;font-weight:700;text-decoration:none;padding:11px 18px;border-radius:9px">` + html.EscapeString(label) + `</a></p>`
}

func Verification(to, link, brand string) Message {
	subject := "Verify your " + brand + " email"
	text := fmt.Sprintf(`Welcome to %s.

Confirm your email address to unlock game imports and analysis:
%s

The link expires in 24 hours. If you did not create this account, you can ignore this email.
`, brand, link)
	body := `<p>Welcome to ` + html.EscapeString(brand) + `. Confirm your email address to unlock game imports and analysis.</p>` +
		button(link, "Verify email") +
		`<p style="font-size:13px;color:#94a3b8">Or paste this link into your browser:<br><span style="word-break:break-all;color:#7dd3fc">` + html.EscapeString(link) + `</span></p>
<p style="font-size:13px;color:#94a3b8">The link expires in 24 hours. If you did not create this account, you can ignore this email.</p>`
	return Message{To: to, Subject: subject, Text: text, HTML: layout(brand, "Verify your email", body)}
}

func PasswordReset(to, link, brand string) Message {
	subject := "Reset your " + brand + " password"
	text := fmt.Sprintf(`Someone requested a password reset for your %s account.

Choose a new password here:
%s

The link expires in 1 hour. If this wasn't you, ignore this email — your password has not changed.
`, brand, link)
	body := `<p>Someone requested a password reset for your account. Choose a new password below.</p>` +
		button(link, "Reset password") +
		`<p style="font-size:13px;color:#94a3b8">Or paste this link into your browser:<br><span style="word-break:break-all;color:#7dd3fc">` + html.EscapeString(link) + `</span></p>
<p style="font-size:13px;color:#94a3b8">The link expires in 1 hour. If this wasn't you, ignore this email — your password has not changed.</p>`
	return Message{To: to, Subject: subject, Text: text, HTML: layout(brand, "Reset your password", body)}
}

func PasswordChanged(to, brand string) Message {
	subject := "Your " + brand + " password was changed"
	text := fmt.Sprintf(`The password for your %s account was just changed.

If this was you, no action is needed. If it wasn't, reset your password immediately and contact support.
`, brand)
	body := `<p>The password for your account was just changed.</p>
<p>If this was you, no action is needed. If it wasn't, reset your password immediately and contact support through the feedback form.</p>`
	return Message{To: to, Subject: subject, Text: text, HTML: layout(brand, "Password changed", body)}
}

func Alert(to, subject, body, brand string) Message {
	text := body + "\n\n— " + brand + " monitoring"
	return Message{
		To:      to,
		Subject: subject,
		Text:    text,
		HTML:    layout(brand, subject, `<pre style="white-space:pre-wrap;font-family:ui-monospace,SFMono-Regular,Menlo,monospace;font-size:13px;color:#e2e8f0;margin:0">`+html.EscapeString(body)+`</pre>`),
	}
}

func FeedbackNotification(to, fromEmail, page, message, brand string) Message {
	subject := "New " + brand + " feedback"
	text := fmt.Sprintf("From: %s\nPage: %s\n\n%s\n", fromEmail, page, message)
	body := `<p style="margin:0 0 12px"><strong>From:</strong> ` + html.EscapeString(fromEmail) + `<br><strong>Page:</strong> ` + html.EscapeString(page) + `</p>
<pre style="white-space:pre-wrap;font-family:ui-monospace,SFMono-Regular,Menlo,monospace;font-size:13px;background:#020617;border:1px solid #1e293b;border-radius:8px;padding:12px;margin:0">` + html.EscapeString(message) + `</pre>`
	return Message{To: to, Subject: subject, Text: text, HTML: layout(brand, "New feedback", body)}
}

func Test(to, brand string) Message {
	return Message{
		To:      to,
		Subject: brand + " email test",
		Text:    "If you can read this, " + brand + " can send email.",
		HTML:    layout(brand, "Email is working", `<p>If you can read this, `+html.EscapeString(brand)+` can send email.</p>`),
	}
}

// PlainTextFromHTML is a tiny fallback for notifications assembled as text.
func PlainTextFromHTML(s string) string {
	return strings.TrimSpace(html.UnescapeString(s))
}
