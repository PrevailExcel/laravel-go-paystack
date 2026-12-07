package client

import (
	"errors"
	"fmt"
	"net/http"
)

// ErrEmptyMethod is the port of IsNullException: a request was built
// without an HTTP method.
var ErrEmptyMethod = errors.New("paystack: empty method not allowed")

// ErrVerificationFailed is the port of PaymentVerificationFailedException:
// Paystack didn't confirm the transaction.
var ErrVerificationFailed = &VerificationError{}

// VerificationError reports a transaction Paystack didn't verify. It renders
// as 402 Payment Required in Laravel Go because it has a StatusCode method.
type VerificationError struct {
	Reference string
}

func (e *VerificationError) Error() string {
	if e.Reference == "" {
		return "Invalid Transaction Reference"
	}

	return fmt.Sprintf("Invalid Transaction Reference: %s", e.Reference)
}

// StatusCode is the HTTP status Laravel Go renders the error with.
func (*VerificationError) StatusCode() int { return http.StatusPaymentRequired }

// Is lets errors.Is(err, ErrVerificationFailed) match any VerificationError.
func (*VerificationError) Is(target error) bool {
	_, ok := target.(*VerificationError)

	return ok
}

// APIError is a non-2xx answer from Paystack.
type APIError struct {
	StatusCode int
	Message    string
	Response   *Response
}

func (e *APIError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("paystack: request failed with HTTP %d", e.StatusCode)
	}

	return fmt.Sprintf("paystack: %s (HTTP %d)", e.Message, e.StatusCode)
}
