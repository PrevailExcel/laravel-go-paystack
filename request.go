package paystack

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"go.laravel.com/web"

	"github.com/PrevailExcel/laravel-go-paystack/client"
)

// PaymentForm is the form the PHP package read from the request: the
// fields of a checkout form, posted to the route that redirects to Paystack.
// Split and Metadata are JSON strings in hidden inputs, as before.
type PaymentForm struct {
	Amount            int64    `json:"amount"`
	Quantity          int64    `json:"quantity"`
	Reference         string   `json:"reference"`
	Email             string   `json:"email"`
	Channels          []string `json:"channels"`
	Plan              string   `json:"plan"`
	FirstName         string   `json:"first_name"`
	LastName          string   `json:"last_name"`
	CallbackURL       string   `json:"callback_url"`
	Currency          string   `json:"currency"`
	Subaccount        string   `json:"subaccount"`
	TransactionCharge int64    `json:"transaction_charge"`
	SplitCode         string   `json:"split_code"`
	Split             string   `json:"split"`
	Metadata          string   `json:"metadata"`
}

// PaymentRequestFrom reads a [PaymentForm] from r's body, the way the PHP
// package's makePaymentRequest() read request(). A missing quantity counts
// as one and a missing currency as NGN.
func PaymentRequestFrom(r *web.Request) (client.PaymentRequest, error) {
	var form PaymentForm
	if err := r.BindInto(&form); err != nil {
		return client.PaymentRequest{}, err
	}

	data := client.PaymentRequest{
		Amount:            form.Amount,
		Quantity:          form.Quantity,
		Reference:         form.Reference,
		Email:             form.Email,
		Channels:          form.Channels,
		Plan:              form.Plan,
		FirstName:         form.FirstName,
		LastName:          form.LastName,
		CallbackURL:       form.CallbackURL,
		Currency:          form.Currency,
		Subaccount:        form.Subaccount,
		TransactionCharge: form.TransactionCharge,
		SplitCode:         form.SplitCode,
	}

	var err error
	if data.Split, err = decodeJSONField("split", form.Split); err != nil {
		return data, err
	}
	if data.Metadata, err = decodeJSONField("metadata", form.Metadata); err != nil {
		return data, err
	}

	return data, nil
}

func decodeJSONField(name, raw string) (any, error) {
	if raw == "" {
		return nil, nil
	}

	var value any
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		return nil, web.Errorf(http.StatusUnprocessableEntity, "The %s field must be valid JSON.", name)
	}

	return value, nil
}

// RedirectNow reads the checkout form from r, initializes the transaction,
// and redirects the customer to Paystack's payment page. It replaces
// Paystack::getAuthorizationUrl()->redirectNow():
//
//	route.Post("/pay", func(r *web.Request) *web.Response {
//		return paystack.From(r).RedirectNow(r)
//	}).Name("pay")
func (p *Paystack) RedirectNow(r *web.Request) *web.Response {
	data, err := PaymentRequestFrom(r)
	if err != nil {
		return web.Fail(err)
	}

	return p.RedirectWith(r, data)
}

// RedirectWith initializes a transaction from data you built yourself and
// redirects the customer to Paystack's payment page, the equivalent of
// Paystack::getAuthorizationUrl($data)->redirectNow().
func (p *Paystack) RedirectWith(r *web.Request, data client.PaymentRequest) *web.Response {
	url, err := p.GetAuthorizationURL(r, data)
	if err != nil {
		return web.Fail(err)
	}

	return web.Redirect(url)
}

// CallbackReference returns the reference Paystack appends to your callback
// URL: the trxref query parameter, or reference when trxref is missing.
func CallbackReference(r *web.Request) string {
	query := r.URL.Query()
	if ref := query.Get("trxref"); ref != "" {
		return ref
	}

	return query.Get("reference")
}

// PaymentDataFrom verifies the transaction on Paystack's callback request
// and returns its details, like Paystack::getPaymentData(). When Paystack
// didn't confirm the payment, the error matches client.ErrVerificationFailed
// and renders as 402 Payment Required if you pass it to web.Fail:
//
//	func Callback(r *web.Request) *web.Response {
//		payment, err := paystack.From(r).PaymentDataFrom(r)
//		if err != nil {
//			return web.Fail(err)
//		}
//		var tx client.Transaction
//		_ = payment.Decode(&tx)
//		// Record the payment, then redirect...
//	}
func (p *Paystack) PaymentDataFrom(r *web.Request) (*client.Response, error) {
	return p.GetPaymentData(r, CallbackReference(r))
}

// IsCallbackValid reports whether the transaction on Paystack's callback
// request was paid.
func (p *Paystack) IsCallbackValid(r *web.Request) (bool, error) {
	return p.IsTransactionVerificationValid(r, CallbackReference(r))
}

// HandleWebhook answers POST requests from Paystack at Config.WebhookPath.
// It checks the X-Paystack-Signature header against your secret key, then
// passes the event to Config.OnWebhook.
func (p *Paystack) HandleWebhook(r *web.Request) *web.Response {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return web.Fail(fmt.Errorf("paystack: reading the webhook: %w", err))
	}

	event, err := client.ParseWebhook(body, r.Header.Get(client.SignatureHeader), p.cfg.SecretKey)
	if errors.Is(err, client.ErrInvalidSignature) {
		return web.Abortf(http.StatusUnauthorized, "Invalid Paystack signature.")
	}
	if err != nil {
		return web.Abortf(http.StatusBadRequest, "Invalid Paystack webhook payload.")
	}

	if p.cfg.OnWebhook != nil {
		if err := p.cfg.OnWebhook(r, event); err != nil {
			return web.Fail(err)
		}
	}

	return web.Text("ok")
}
