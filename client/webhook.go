package client

import (
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
)

// SignatureHeader is the header Paystack signs webhooks in.
const SignatureHeader = "X-Paystack-Signature"

// ErrInvalidSignature is returned for a webhook whose signature doesn't match.
var ErrInvalidSignature = errors.New("paystack: invalid webhook signature")

// Event is a Paystack webhook event, such as charge.success.
type Event struct {
	Event string          `json:"event"`
	Data  json.RawMessage `json:"data"`
}

// Decode unmarshals the event's data into v.
func (e *Event) Decode(v any) error {
	return json.Unmarshal(e.Data, v)
}

// VerifySignature reports whether signature is the HMAC-SHA512 of body
// under secretKey, as Paystack sends in the X-Paystack-Signature header.
func VerifySignature(body []byte, signature, secretKey string) bool {
	if signature == "" || secretKey == "" {
		return false
	}

	want, err := hex.DecodeString(signature)
	if err != nil {
		return false
	}

	mac := hmac.New(sha512.New, []byte(secretKey))
	mac.Write(body)

	return hmac.Equal(mac.Sum(nil), want)
}

// Sign returns the signature Paystack would send for body. Use it in tests.
func Sign(body []byte, secretKey string) string {
	mac := hmac.New(sha512.New, []byte(secretKey))
	mac.Write(body)

	return hex.EncodeToString(mac.Sum(nil))
}

// ParseWebhook checks body's signature and decodes the event.
func ParseWebhook(body []byte, signature, secretKey string) (*Event, error) {
	if !VerifySignature(body, signature, secretKey) {
		return nil, ErrInvalidSignature
	}

	var event Event
	if err := json.Unmarshal(body, &event); err != nil {
		return nil, err
	}

	return &event, nil
}
