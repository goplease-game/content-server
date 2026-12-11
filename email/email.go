// Package email ...
package email

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"sync"

	"github.com/goplease-game/content-server/app"
)

var (
	// ErrInvalidDriver indicates that the configured email driver name is not recognized or supported.
	ErrInvalidDriver = errors.New("invalid email driver")
)

var initDriverOnce sync.Once
var driver Sender

const (
	// SMTPDriver is used to identify the standard SMTP email sending implementation.
	SMTPDriver = "smtp"

	// TestDriver is used to identify the in-memory email sender implementation for testing purposes.
	TestDriver = "test"
)

//go:embed *.html
var templateFiles embed.FS
var templates = template.Must(template.ParseFS(templateFiles, "*.html"))

// Sender is the interface defining the capability to send an email message.
type Sender interface {
	Send(to string, c Composer) error
}

// Composer is the interface defining the components required to compose a full email message.
type Composer interface {
	Subject() string
	TemplateName() string
	Variables() map[string]any
}

// Send initializes the appropriate email driver (if not already done) and dispatches the email.
func Send(to string, c Composer) (err error) {
	err = initDriver()
	if err != nil {
		return
	}

	return driver.Send(to, c)
}

// NowSender is a Sender that can also send an email right away, where Send
// may send it in the background and not tell whether it went.
type NowSender interface {
	SendNow(to string, c Composer) error
}

// SendNow dispatches the email and returns once it was sent, or why it
// could not be, in any environment. Call it off the request.
func SendNow(to string, c Composer) error {
	err := initDriver()
	if err != nil {
		return err
	}

	if s, ok := driver.(NowSender); ok {
		return s.SendNow(to, c)
	}

	return driver.Send(to, c)
}

// errInitDriver is why the driver could not be set up, if it could not.
var errInitDriver error

// initDriver sets up the driver the config names, once.
func initDriver() error {
	initDriverOnce.Do(func() {
		conf := app.Config().Email
		switch conf.Driver {
		case SMTPDriver:
			driver, errInitDriver = NewSMTPSender()
		case TestDriver:
			driver = new(TestSender)
		default:
			errInitDriver = fmt.Errorf("driver '%s': %w", conf.Driver, ErrInvalidDriver)
		}
	})

	return errInitDriver
}

// TemplateData represents the data that passed to the base email layout template.
type TemplateData struct {
	Subject string
	Body    template.HTML
}

func renderTemplate(c Composer) (result string, err error) {
	var buff bytes.Buffer

	err = templates.ExecuteTemplate(&buff, c.TemplateName()+".html", c.Variables())
	if err != nil {
		return
	}

	var tBuff bytes.Buffer

	err = templates.ExecuteTemplate(&tBuff, "template.html", TemplateData{
		Subject: c.Subject(),
		Body:    template.HTML(buff.String()), //nolint:gosec
	})
	if err != nil {
		return
	}

	return tBuff.String(), nil
}

// Attachment is a file sent with an email.
type Attachment struct {
	Name string
	Data []byte
}

// Attacher is a Composer whose email carries files.
type Attacher interface {
	Attachments() []Attachment
}
