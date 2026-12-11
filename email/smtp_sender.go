package email

import (
	"bytes"
	"fmt"
	"log"

	"github.com/goplease-game/content-server/app"
	"github.com/wneessen/go-mail"
)

// SMTPSender is an implementation Sender interface,
// responsible for sending emails via an external SMTP server.
type SMTPSender struct {
	client *mail.Client
}

// NewSMTPSender creates and initializes a new SMTPSender instance.
func NewSMTPSender() (*SMTPSender, error) {
	conf := app.Config().Email.SMTP

	client, err := mail.NewClient(conf.Host,
		mail.WithPort(conf.Port),
		mail.WithSMTPAuth(mail.SMTPAuthPlain),
		mail.WithUsername(conf.Username),
		mail.WithPassword(conf.Password),
		mail.WithDebugLog(),
	)
	if err != nil {
		return nil, err
	}

	return &SMTPSender{
		client: client,
	}, nil
}

// Send delivers an email composed by the given Composer to the specified
// recipient address.
//
// In production environment, the email is sent asynchronously in a goroutine
// and any send error is logged but not returned to the caller.
func (s *SMTPSender) Send(to string, c Composer) (err error) {
	if app.Config().IsProductionEnv() {
		go func() {
			err = s.send(to, c)
			if err != nil {
				log.Println("SMTP send error:", err)
			}
		}()
		return nil
	}

	return s.send(to, c)
}

// SendNow sends the email right away, in any environment, and returns
// why it could not.
func (s *SMTPSender) SendNow(to string, c Composer) error {
	return s.send(to, c)
}

// send composes and dispatches an email message to the specified recipient using the configured SMTP server.
func (s *SMTPSender) send(to string, c Composer) (err error) {
	message, err := compose(app.Config().Email.From, to, c)
	if err != nil {
		return err
	}

	err = s.client.DialAndSend(message)
	if err != nil {
		log.Printf("failed to deliver mail: %s", err)

		return err
	}

	return nil
}

// compose builds the message c makes, sent by the from address to the to
// one, with its attachments.
func compose(from, to string, c Composer) (*mail.Msg, error) {
	body, err := renderTemplate(c)
	if err != nil {
		return nil, err
	}

	message := mail.NewMsg()

	err = message.From(from)
	if err != nil {
		return nil, fmt.Errorf("send email: %w", err)
	}

	err = message.To(to)
	if err != nil {
		return nil, fmt.Errorf("send email: %w", err)
	}

	message.Subject("gopl: " + c.Subject())
	message.SetBodyString(mail.TypeTextHTML, body)

	if a, ok := c.(Attacher); ok {
		for _, f := range a.Attachments() {
			err = message.AttachReader(f.Name, bytes.NewReader(f.Data))
			if err != nil {
				return nil, fmt.Errorf("attach %s: %w", f.Name, err)
			}
		}
	}

	return message, nil
}
