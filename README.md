[![Ferry](https://ferry.buzo.ng/badge/go/prevailexcel/laravel-go-paystack)](https://ferry.buzo.ng/packages/go/prevailexcel/laravel-go-paystack)

# Laravel Go Paystack

A Laravel Go package for working with [Paystack](https://paystack.com) seamlessly. It is a port of [unicodeveloper/laravel-paystack](https://github.com/unicodeveloper/laravel-paystack) to [Laravel Go](https://laravel.com/go), with the same features and method names, written the Go way.

The Paystack calls live in the `client` subpackage, which uses only the Go standard library, so you can also use it in any Go program without Laravel.

## Installation

Laravel Go needs Go 1.27 or later.

```sh
go get github.com/PrevailExcel/laravel-go-paystack
```

Add the package in `bootstrap/app.go`:

```go
import (
	paystack "github.com/PrevailExcel/laravel-go-paystack"
	laravel "go.laravel.com"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{paystack.New()},
		// ...
	}
}
```

## Configuration

Add your keys to `.env`. You can find them on your [Paystack dashboard](https://dashboard.paystack.co/#/settings/developer).

```env
PAYSTACK_PUBLIC_KEY=pk_xxxxxxxx
PAYSTACK_SECRET_KEY=sk_xxxxxxxx
PAYSTACK_PAYMENT_URL=https://api.paystack.co
MERCHANT_EMAIL=you@example.com
```

`PAYSTACK_SECRET_KEY` is required: the application won't start without it. `PAYSTACK_PAYMENT_URL` defaults to `https://api.paystack.co`.

To set values in code, pass configure functions to `New`. They run after the environment is read:

```go
paystack.New(func(cfg *paystack.Config) {
	cfg.OnWebhook = listeners.Paystack
	cfg.HTTPClient = &http.Client{Timeout: 10 * time.Second}
})
```

Set your callback URL on the Paystack dashboard, for example `https://yourapp.com/payment/callback`.

## Usage

### Routes

```go
// routes/web.go
func Web(route *routing.Router, cfg *config.Config) {
	route.Post("/pay", payments.Redirect).Name("pay")
	route.Get("/payment/callback", payments.Callback)
}
```

### The checkout form

The form posts the same fields as the PHP package. `amount` is in kobo, and `metadata` and `split` are JSON strings in hidden inputs. `{{ paystackRef }}` replaces `{{ Paystack::genTranxRef() }}`.

```html
<form method="POST" action="{{ route "pay" }}">
    {{ csrfField }}
    <input type="hidden" name="email" value="otemuyiwa@somewhere.com">
    <input type="hidden" name="amount" value="800000">
    <input type="hidden" name="quantity" value="3">
    <input type="hidden" name="currency" value="NGN">
    <input type="hidden" name="reference" value="{{ paystackRef }}">
    <input type="hidden" name="metadata" value='{"key_name":"value"}'>
    <button type="submit">Pay Now!</button>
</form>
```

### The handlers

```go
package payments

import (
	paystack "github.com/PrevailExcel/laravel-go-paystack"
	"github.com/PrevailExcel/laravel-go-paystack/client"
	"go.laravel.com/web"
)

// Redirect sends the customer to Paystack's payment page.
func Redirect(r *web.Request) *web.Response {
	return paystack.From(r).RedirectNow(r)
}

// Callback is where Paystack sends the customer back.
func Callback(r *web.Request) *web.Response {
	payment, err := paystack.From(r).PaymentDataFrom(r)
	if err != nil {
		return web.Fail(err) // 402 when Paystack didn't confirm the payment
	}

	var tx client.Transaction
	if err := payment.Decode(&tx); err != nil {
		return web.Fail(err)
	}

	// tx.Reference, tx.Amount, tx.Customer, tx.Authorization["authorization_code"]...
	// Save the payment, then redirect.
	return web.RedirectRoute("orders.index")
}
```

To build the payment yourself instead of reading it from a form, use `RedirectWith`:

```go
return paystack.From(r).RedirectWith(r, client.PaymentRequest{
	Amount:    800000,
	Email:     user.Email,
	Reference: client.GenTranxRef(),
	Metadata:  map[string]any{"order_id": order.ID},
})
```

### For a detached frontend (API)

```go
func Initialize(r *web.Request) *web.Response {
	auth, err := paystack.From(r).GetAuthorizationResponse(r, client.PaymentRequest{
		Amount: 800000,
		Email:  "customer@example.com",
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(auth) // authorization_url, access_code, reference
}
```

### Webhooks

Set `OnWebhook` and the package registers `POST /paystack/webhook` (change it with `PAYSTACK_WEBHOOK_PATH`). It runs without sessions or CSRF, checks the `X-Paystack-Signature` header against your secret key, and passes the event to your function:

```go
paystack.New(func(cfg *paystack.Config) {
	cfg.OnWebhook = func(ctx context.Context, event *client.Event) error {
		if event.Event != "charge.success" {
			return nil
		}
		var tx client.Transaction
		if err := event.Decode(&tx); err != nil {
			return err
		}
		// Fulfil the order for tx.Reference...
		return nil
	}
})
```

Returning an error answers Paystack with a 500, so Paystack retries the webhook.

## All methods

Every method takes a `context.Context` first. A `*web.Request` is a context, so pass `r` in handlers. `paystack.From(ctx)` works in handlers, jobs, and commands.

| PHP (`paystack()->…`) | Go (`paystack.From(r).…`) |
| --- | --- |
| `getAuthorizationUrl()->redirectNow()` | `RedirectNow(r)` / `RedirectWith(r, data)` |
| `getAuthorizationUrl($data)` | `GetAuthorizationURL(ctx, data)` |
| `getAuthorizationResponse($data)` | `GetAuthorizationResponse(ctx, data)` |
| `makePaymentRequest($data)` | `MakePaymentRequest(ctx, data)` |
| `getAccessCode()` | `GetAccessCode(ctx, data)` |
| `getPaymentData()` | `PaymentDataFrom(r)` / `GetPaymentData(ctx, ref)` |
| `isTransactionVerificationValid($ref)` | `IsTransactionVerificationValid(ctx, ref)` / `IsCallbackValid(r)` |
| `genTranxRef()` | `GenTranxRef()` / `client.GenTranxRef()` |
| `getAllCustomers()` | `GetAllCustomers(ctx)` |
| `getAllPlans()` | `GetAllPlans(ctx)` |
| `getAllTransactions()` | `GetAllTransactions(ctx)` |
| `exportTransactions()` | `ExportTransactions(ctx, client.ExportParams{…})` |
| `createPlan()` / `fetchPlan($code)` / `updatePlan($code)` | `CreatePlan(ctx, p)` / `FetchPlan(ctx, code)` / `UpdatePlan(ctx, code, p)` |
| `createCustomer()` / `fetchCustomer($id)` / `updateCustomer($id)` | `CreateCustomer(ctx, p)` / `FetchCustomer(ctx, id)` / `UpdateCustomer(ctx, id, p)` |
| `createSubscription()` | `CreateSubscription(ctx, p)` |
| `getAllSubscriptions()` | `GetAllSubscriptions(ctx)` |
| `getCustomerSubscriptions($id)` | `GetCustomerSubscriptions(ctx, id)` |
| `getPlanSubscriptions($id)` | `GetPlanSubscriptions(ctx, id)` |
| `enableSubscription()` / `disableSubscription()` | `EnableSubscription(ctx, t)` / `DisableSubscription(ctx, t)` |
| `fetchSubscription($id)` | `FetchSubscription(ctx, id)` |
| `createPage()` / `getAllPages()` / `fetchPage($id)` / `updatePage($id)` | `CreatePage` / `GetAllPages` / `FetchPage` / `UpdatePage` |
| `createSubAccount()` / `fetchSubAccount($code)` | `CreateSubAccount(ctx, p)` / `FetchSubAccount(ctx, code)` |
| `listSubAccounts($perPage, $page)` / `updateSubAccount($code)` | `ListSubAccounts(ctx, perPage, page)` / `UpdateSubAccount(ctx, code, p)` |
| `getBanks($country, $perPage, $useCursor)` | `GetBanks(ctx, client.BankParams{…})` |
| `confirmAccount($account, $bank)` | `ConfirmAccount(ctx, account, bankCode)` |

Methods that return one record give a `*client.Response` with `Status`, `Message`, and raw `Data`. Call `Decode(&v)` for a typed value or `Map()` for a map. List methods return `[]map[string]any`, the data the PHP methods returned.

## What changed from the PHP package

- **No hidden request reading.** PHP methods like `createPlan()` read `request()` directly. In Go, you pass a params struct (`client.PlanParams`, `client.CustomerParams`, and so on), so the same methods work in jobs and commands too. Only `RedirectNow` and `PaymentDataFrom` read the request, because that's their job.
- **No shared state.** The PHP class stored the last response and URL on the object. One Go value serves every request at once, so each method returns its result instead.
- **Errors, not exceptions.** `IsNullException` is `client.ErrEmptyMethod`. `PaymentVerificationFailedException` is `client.ErrVerificationFailed`; check it with `errors.Is`. It renders as 402 when passed to `web.Fail`. A Paystack error answer is a `*client.APIError`.
- **Stricter verification.** The PHP package treated a payment as valid when the message was "Verification successful", which Paystack also returns for failed and abandoned payments. This port also requires the transaction's status to be `success`.
- **Small fixes.** `exportTransactions` sends its filters as query parameters instead of a GET body, `getBanks` sends `use_cursor=false` correctly, and path values are URL-escaped.
- **New:** signed webhooks, `paystackKey` in views for Paystack Inline, and a typed `client.Transaction`.

## Without Laravel

```go
c := client.New(os.Getenv("PAYSTACK_SECRET_KEY"))
url, err := c.GetAuthorizationURL(ctx, client.PaymentRequest{Amount: 500000, Email: "a@b.co"})
```

## Testing

```sh
go test ./...
```

## Credits

- [Prosper Otemuyiwa](https://github.com/unicodeveloper), author of the original laravel-paystack
- [Chimeremeze Prevail Ejimadu](https://github.com/PrevailExcel), Laravel Go port

## License

MIT. See [LICENSE.md](LICENSE.md).
