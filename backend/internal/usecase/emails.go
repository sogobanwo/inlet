package usecase

import (
	"bytes"
	"fmt"
	"html/template"
	"strings"
	"time"
)

// Email is a message ready to send. After TTL it is no longer worth sending.
type Email struct {
	To, Subject, Text, HTML string
	TTL                     time.Duration
}

const alertTTL = 24 * time.Hour

// Emails writes every message Inlet sends. PublicURL is where the site is served.
type Emails struct{ PublicURL string }

type emailBody struct {
	Title  string
	Lines  []string
	Code   string
	Button string
	URL    string
	Note   string
}

var emailHTML = template.Must(template.New("email").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>{{.Title}}</title></head>
<body style="margin:0;padding:32px 16px;background:#f3f5f9;font-family:-apple-system,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;color:#131a2b">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0"><tr><td align="center">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:480px;background:#ffffff;border-radius:12px"><tr><td style="padding:32px">
<p style="margin:0 0 24px;font-size:18px;font-weight:700">Inlet</p>
<h1 style="margin:0 0 12px;font-size:20px;line-height:1.35">{{.Title}}</h1>
{{range .Lines}}<p style="margin:0 0 12px;font-size:15px;line-height:1.6">{{.}}</p>
{{end}}{{if .Code}}<p style="margin:20px 0;padding:16px;background:#f3f5f9;border-radius:8px;text-align:center;font-size:30px;font-weight:700;letter-spacing:8px">{{.Code}}</p>
{{end}}{{if .URL}}<p style="margin:24px 0"><a href="{{.URL}}" style="display:inline-block;padding:12px 20px;background:#1f4fd8;border-radius:8px;color:#ffffff;font-size:15px;font-weight:600;text-decoration:none">{{.Button}}</a></p>
{{end}}<p style="margin:20px 0 0;font-size:13px;line-height:1.6;color:#5b6478">{{.Note}}</p>
</td></tr></table></td></tr></table></body></html>
`))

func (b emailBody) email(to, subject string, ttl time.Duration) Email {
	var html bytes.Buffer
	if err := emailHTML.Execute(&html, b); err != nil {
		panic(err) // the template and its data are both fixed above
	}
	parts := append([]string{b.Title}, b.Lines...)
	if b.Code != "" {
		parts = append(parts, b.Code)
	}
	if b.URL != "" {
		parts = append(parts, b.Button+": "+b.URL)
	}
	parts = append(parts, b.Note)
	return Email{To: to, Subject: subject, Text: strings.Join(parts, "\n\n") + "\n", HTML: html.String(), TTL: ttl}
}

func (e Emails) url(path string) string { return strings.TrimRight(e.PublicURL, "/") + path }

// The token follows a #, which browsers never send to a server.
func (e Emails) joinURL(token string) string { return e.url("/join#" + token) }

// SignUpCode names nobody: anyone can type any email into the sign-up form.
func (e Emails) SignUpCode(to, code string) Email {
	return emailBody{
		Title: "Confirm your email", Lines: []string{"Enter this code to finish creating your Inlet account."}, Code: code,
		Note: "It works for 10 minutes. If you didn't ask for it, ignore this email and no account will be made.",
	}.email(to, code+" is your Inlet code", businessCodeTTL)
}

func (e Emails) AlreadyRegistered(to string) Email {
	return emailBody{
		Title:  "You already have an Inlet account",
		Lines:  []string{"Someone, probably you, tried to create an account with this email. It's already in use, so sign in instead. You can also set a new password from that page."},
		Button: "Sign in", URL: e.url("/signin"),
		Note: "If this wasn't you, ignore this email. Nothing has changed.",
	}.email(to, "You already have an Inlet account", businessCodeTTL)
}

func (e Emails) SignInCode(to, code string) Email {
	return emailBody{
		Title: "Finish signing in", Lines: []string{"Enter this code to sign in to Inlet on a new device."}, Code: code,
		Note: "It works for 10 minutes. Never share it. If you aren't signing in, someone knows your password: change it now.",
	}.email(to, code+" is your Inlet code", businessCodeTTL)
}

// StaffCode is for Inlet's own staff, every time they sign in.
func (e Emails) StaffCode(to, code string) Email {
	return emailBody{
		Title: "Staff sign-in", Lines: []string{"Enter this code to open the Inlet staff console."}, Code: code,
		Note: "It works for 10 minutes. Never share it. If you aren't signing in, someone knows your password: tell a superadmin now.",
	}.email(to, code+" is your Inlet staff code", businessCodeTTL)
}

func (e Emails) NewSignIn(to string, at time.Time) Email {
	return emailBody{
		Title:  "New sign-in to your account",
		Lines:  []string{fmt.Sprintf("Your Inlet account was signed in to on a new device on %s.", at.UTC().Format("January 2, 2006 at 15:04 UTC"))},
		Button: "Set a new password", URL: e.url("/forgot"),
		Note: "If this was you, there's nothing to do. If not, set a new password now. That signs out every device.",
	}.email(to, "New sign-in to your Inlet account", alertTTL)
}

func (e Emails) PasswordReset(to, token string) Email {
	return emailBody{
		Title: "Set a new password", Lines: []string{"Use this link to choose a new password for your Inlet account."},
		Button: "Set a new password", URL: e.joinURL(token),
		Note: "It works once, for 1 hour. If you didn't ask for it, ignore this email and your password stays the same.",
	}.email(to, "Set a new Inlet password", passwordResetTTL)
}

func (e Emails) PasswordChanged(to string) Email {
	return emailBody{
		Title: "Your password was changed", Lines: []string{"The password for your Inlet account was just changed, and your other devices were signed out."},
		Button: "Set a new password", URL: e.url("/forgot"),
		Note: "If this was you, there's nothing to do. If not, set a new password now.",
	}.email(to, "Your Inlet password was changed", alertTTL)
}

func (e Emails) Invite(to, token string, from BusinessIdentity, role BusinessRole) Email {
	return emailBody{
		Title:  "Join " + from.BusinessName + " on Inlet",
		Lines:  []string{fmt.Sprintf("%s (%s) invited you to join %s as %s.", from.Name, from.Email, from.BusinessName, withArticle(role))},
		Button: "Accept the invite", URL: e.joinURL(token),
		Note: "The link works once, for 7 days. If you don't know this person, ignore this email.",
	}.email(to, from.Name+" invited you to "+from.BusinessName+" on Inlet", alertTTL)
}

// OwnerLink is sent by Inlet's staff to the email on a customer's account.
func (e Emails) OwnerLink(to, token string) Email {
	return emailBody{
		Title: "Open your Inlet account", Lines: []string{"Inlet's team sent you this link. Use it to choose a password and open your dashboard."},
		Button: "Open your account", URL: e.joinURL(token),
		Note: "It works once, for 7 days.",
	}.email(to, "Open your Inlet account", alertTTL)
}

// KeyChanged tells an owner that a key was "created" or "revoked".
func (e Emails) KeyChanged(to, change, key string, by BusinessIdentity) Email {
	return emailBody{
		Title:  "API key " + change,
		Lines:  []string{fmt.Sprintf("%s (%s) %s the API key “%s” for %s.", by.Name, by.Email, change, key, by.BusinessName)},
		Button: "See your API keys", URL: e.url("/dashboard/keys"),
		Note: "You get this because you're an owner. If you didn't expect it, check your keys and your team.",
	}.email(to, "API key "+change+" for "+by.BusinessName, alertTTL)
}

// Announcement goes to every owner. It has days to go out, in case a daily limit
// spreads it over more than one.
func (e Emails) Announcement(to, subject string, paragraphs []string) Email {
	return emailBody{
		Title: subject, Lines: paragraphs, Note: "You get this because you own a business account on Inlet.",
	}.email(to, subject, 5*24*time.Hour)
}

func withArticle(role BusinessRole) string {
	if role == BusinessOwner {
		return "an owner"
	}
	return "a " + string(role)
}
