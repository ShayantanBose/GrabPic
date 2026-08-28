package mailer

import (
	"context"
	"fmt"

	"github.com/resend/resend-go/v2"
)

type Mailer interface {
	SendWelcome(ctx context.Context, toEmail, username string) error
	SendNewDeviceAlert(ctx context.Context, toEmail, ip string) error
	SendConfirmEmail(ctx context.Context, toEmail, username, confirmURL string) error
}

type ResendMailer struct {
	Client    *resend.Client
	FromEmail string
}

func NewResendMailer(apiKey, fromEmail string) *ResendMailer {
	return &ResendMailer{
		Client:    resend.NewClient(apiKey),
		FromEmail: fromEmail,
	}
}

func (m *ResendMailer) SendWelcome(ctx context.Context, toEmail, username string) error {
	_, err := m.Client.Emails.SendWithContext(ctx, &resend.SendEmailRequest{
		From:    m.FromEmail,
		To:      []string{toEmail},
		Subject: "Welcome to GrabPic",
		Html: fmt.Sprintf(
			`<p>Hi %s,</p><p>Your account is verified and ready. Start uploading event photos or find yourself in a gallery.</p>`,
			username,
		),
	})
	return err
}

func (m *ResendMailer) SendNewDeviceAlert(ctx context.Context, toEmail, ip string) error {
	_, err := m.Client.Emails.SendWithContext(ctx, &resend.SendEmailRequest{
		From:    m.FromEmail,
		To:      []string{toEmail},
		Subject: "New login detected",
		Html: fmt.Sprintf(
			`<p>A new login to your GrabPic account was detected from IP %s.</p><p>If this wasn't you, reset your password immediately.</p>`,
			ip,
		),
	})
	return err
}

func (m *ResendMailer) SendConfirmEmail(ctx context.Context, toEmail, username, confirmURL string) error {
	_, err := m.Client.Emails.SendWithContext(ctx, &resend.SendEmailRequest{
		From:    m.FromEmail,
		To:      []string{toEmail},
		Subject: "Verify your GrabPic account",
		Html: fmt.Sprintf(
			`<p>Hi %s,</p><p>Confirm your email to activate your account:</p><p><a href="%s">Verify Email</a></p><p>This link expires in 24 hours.</p>`,
			username, confirmURL,
		),
	})
	return err
}
