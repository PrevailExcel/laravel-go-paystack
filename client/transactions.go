package client

import (
	"context"
	"net/url"
)

// Messages Paystack returns from transaction verification.
const (
	// VS is the message on a verification call that reached a transaction.
	VS = "Verification successful"
	// ITF is the message for an unknown reference.
	ITF = "Invalid transaction reference"
)

// DefaultCurrency is used when a payment request names no currency.
const DefaultCurrency = "NGN"

// PaymentRequest is the payload for initializing a transaction. Amount is in
// the currency's subunit (kobo for NGN). Empty fields are left out.
type PaymentRequest struct {
	Amount            int64    `json:"amount"`
	Email             string   `json:"email"`
	Reference         string   `json:"reference,omitempty"`
	Currency          string   `json:"currency,omitempty"`
	CallbackURL       string   `json:"callback_url,omitempty"`
	Channels          []string `json:"channels,omitempty"`
	Plan              string   `json:"plan,omitempty"`
	FirstName         string   `json:"first_name,omitempty"`
	LastName          string   `json:"last_name,omitempty"`
	Subaccount        string   `json:"subaccount,omitempty"`
	TransactionCharge int64    `json:"transaction_charge,omitempty"`
	Bearer            string   `json:"bearer,omitempty"`
	// SplitCode uses a split you created on the dashboard.
	SplitCode string `json:"split_code,omitempty"`
	// Split is a dynamic split, such as
	// {"type":"percentage","subaccounts":[{"subaccount":"ACCT_x","share":30}]}.
	Split any `json:"split,omitempty"`
	// Metadata is returned on verification and webhooks, such as
	// {"custom_fields":[{"display_name":"Cart Id","variable_name":"cart_id","value":"2"}]}.
	Metadata any `json:"metadata,omitempty"`

	// Quantity multiplies Amount before sending, as the PHP package did
	// with the quantity form field. Zero or one leaves Amount as it is.
	Quantity int64 `json:"-"`
}

// Authorization is the data Paystack returns when a transaction is initialized.
type Authorization struct {
	AuthorizationURL string `json:"authorization_url"`
	AccessCode       string `json:"access_code"`
	Reference        string `json:"reference"`
}

// Transaction is the commonly used part of a transaction record. Use
// [Response.Decode] or [Response.Map] for every field.
type Transaction struct {
	ID              int64          `json:"id"`
	Status          string         `json:"status"`
	Reference       string         `json:"reference"`
	Amount          int64          `json:"amount"`
	Currency        string         `json:"currency"`
	Channel         string         `json:"channel"`
	GatewayResponse string         `json:"gateway_response"`
	PaidAt          string         `json:"paid_at"`
	CreatedAt       string         `json:"created_at"`
	Metadata        any            `json:"metadata"`
	Customer        map[string]any `json:"customer"`
	Authorization   map[string]any `json:"authorization"`
}

// MakePaymentRequest initializes a transaction and returns Paystack's whole
// response. The currency defaults to NGN.
func (c *Client) MakePaymentRequest(ctx context.Context, data PaymentRequest) (*Response, error) {
	if data.Quantity > 1 {
		data.Amount *= data.Quantity
	}
	if data.Currency == "" {
		data.Currency = DefaultCurrency
	}

	return c.post(ctx, "/transaction/initialize", data)
}

// GetAuthorizationResponse initializes a transaction and returns the
// authorization URL, access code, and reference. It suits an API backend
// for a detached UI, which can't redirect.
func (c *Client) GetAuthorizationResponse(ctx context.Context, data PaymentRequest) (*Authorization, error) {
	res, err := c.MakePaymentRequest(ctx, data)
	if err != nil {
		return nil, err
	}

	var auth Authorization
	if err := res.Decode(&auth); err != nil {
		return nil, err
	}

	return &auth, nil
}

// GetAuthorizationURL initializes a transaction and returns the Paystack
// payment page URL to send the customer to.
func (c *Client) GetAuthorizationURL(ctx context.Context, data PaymentRequest) (string, error) {
	auth, err := c.GetAuthorizationResponse(ctx, data)
	if err != nil {
		return "", err
	}

	return auth.AuthorizationURL, nil
}

// GetAccessCode initializes a transaction and returns its access code, for
// Paystack's inline popup.
func (c *Client) GetAccessCode(ctx context.Context, data PaymentRequest) (string, error) {
	auth, err := c.GetAuthorizationResponse(ctx, data)
	if err != nil {
		return "", err
	}

	return auth.AccessCode, nil
}

// VerifyTransaction calls Paystack's verify endpoint for reference and
// returns the whole response, whatever the transaction's status.
func (c *Client) VerifyTransaction(ctx context.Context, reference string) (*Response, error) {
	return c.get(ctx, "/transaction/verify/"+segment(reference), nil)
}

// IsTransactionVerificationValid reports whether reference is a transaction
// Paystack verified as paid. Unlike the PHP package, which only checked the
// message, this also requires the transaction's status to be "success", so
// failed or abandoned transactions don't count as paid.
func (c *Client) IsTransactionVerificationValid(ctx context.Context, reference string) (bool, error) {
	_, ok, err := c.verify(ctx, reference)

	return ok, err
}

// GetPaymentData verifies reference and returns the response when the
// payment succeeded, or an error matching [ErrVerificationFailed] when it
// didn't.
func (c *Client) GetPaymentData(ctx context.Context, reference string) (*Response, error) {
	res, ok, err := c.verify(ctx, reference)
	if err != nil {
		return nil, err
	}
	if !ok {
		return res, &VerificationError{Reference: reference}
	}

	return res, nil
}

func (c *Client) verify(ctx context.Context, reference string) (*Response, bool, error) {
	if reference == "" {
		return nil, false, &VerificationError{}
	}

	res, err := c.VerifyTransaction(ctx, reference)
	if err != nil {
		// Paystack answers an unknown reference with 400 and ITF: that's
		// an invalid payment, not a failure to reach Paystack.
		if apiErr, isAPI := err.(*APIError); isAPI && apiErr.StatusCode < 500 {
			return apiErr.Response, false, nil
		}

		return nil, false, err
	}
	if res.Message != VS {
		return res, false, nil
	}

	var tx Transaction
	if err := res.Decode(&tx); err != nil {
		return res, false, nil
	}

	return res, tx.Status == "success", nil
}

// GetAllTransactions returns the data of the transactions list.
func (c *Client) GetAllTransactions(ctx context.Context) ([]map[string]any, error) {
	res, err := c.get(ctx, "/transaction", nil)
	if err != nil {
		return nil, err
	}

	return res.List(), nil
}

// ExportParams filters a transactions export. Dates are YYYY-MM-DD.
type ExportParams struct {
	From    string
	To      string
	Settled *bool
}

// ExportTransactions asks Paystack for a CSV export of transactions.
func (c *Client) ExportTransactions(ctx context.Context, params ExportParams) (*Response, error) {
	q := url.Values{}
	if params.From != "" {
		q.Set("from", params.From)
	}
	if params.To != "" {
		q.Set("to", params.To)
	}
	if params.Settled != nil {
		if *params.Settled {
			q.Set("settled", "true")
		} else {
			q.Set("settled", "false")
		}
	}

	return c.get(ctx, "/transaction/export", q)
}
