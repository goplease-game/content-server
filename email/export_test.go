package email

import "bytes"

// ComposeRaw returns the raw message c makes, sent by the from address to
// the to one, as it goes over SMTP.
func ComposeRaw(from, to string, c Composer) (string, error) {
	msg, err := compose(from, to, c)
	if err != nil {
		return "", err
	}

	var buf bytes.Buffer
	_, err = msg.WriteTo(&buf)

	return buf.String(), err
}
