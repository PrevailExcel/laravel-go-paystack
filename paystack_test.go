package paystack_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	paystack "github.com/PrevailExcel/laravel-go-paystack"
	"github.com/PrevailExcel/laravel-go-paystack/client"
)

const secret = "sk_test_123"

// fakePaystack answers like Paystack and records the last body it was sent.
func fakePaystack(t *testing.T) (string, *map[string]any) {
	t.Helper()
	sent := map[string]any{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		sent = map[string]any{}
		_ = json.Unmarshal(raw, &sent)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/transaction/initialize":
			io.WriteString(w, `{"status":true,"message":"Authorization URL created","data":{"authorization_url":"https://checkout.paystack.com/abc","access_code":"abc","reference":"ref1"}}`)
		case r.URL.Path == "/transaction/verify/paid":
			io.WriteString(w, `{"status":true,"message":"Verification successful","data":{"status":"success","reference":"paid","amount":15000}}`)
		case strings.HasPrefix(r.URL.Path, "/transaction/verify/"):
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, `{"status":false,"message":"Transaction reference not found"}`)
		default:
			w.WriteHeader(http.StatusNotFound)
			io.WriteString(w, `{"status":false,"message":"not found"}`)
		}
	}))
	t.Cleanup(srv.Close)

	return srv.URL, &sent
}

func newApp(t testing.TB, pkg *paystack.Paystack, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{pkg},
		Routes: laravel.Routes{
			Web: func(route *routing.Router, _ *config.Config) {
				route.Post("/pay", func(r *web.Request) *web.Response {
					return paystack.From(r).RedirectNow(r)
				})
				route.Get("/payment/callback", func(r *web.Request) *web.Response {
					payment, err := paystack.From(r).PaymentDataFrom(r)
					if err != nil {
						return web.Fail(err)
					}
					var tx client.Transaction
					if err := payment.Decode(&tx); err != nil {
						return web.Fail(err)
					}

					return web.Text("paid " + tx.Reference)
				})
			},
		},
	}, with...)
}

func env(base string) laraveltest.Option {
	return laraveltest.Env(map[string]string{
		"PAYSTACK_SECRET_KEY":  secret,
		"PAYSTACK_PUBLIC_KEY":  "pk_test_123",
		"PAYSTACK_PAYMENT_URL": base,
	})
}

func TestTheCheckoutFormRedirectsToPaystack(t *testing.T) {
	base, sent := fakePaystack(t)
	app := newApp(t, paystack.New(), env(base))

	app.WithoutRedirects().Post("/pay", url.Values{
		"email":    {"ada@example.com"},
		"amount":   {"5000"},
		"quantity": {"3"},
		"metadata": {`{"custom_fields":[{"display_name":"Cart Id","variable_name":"cart_id","value":"2"}]}`},
	}).AssertRedirect("https://checkout.paystack.com/abc")

	got := *sent
	if got["amount"].(float64) != 15000 || got["currency"] != "NGN" || got["email"] != "ada@example.com" {
		t.Fatalf("sent %v", got)
	}
	if _, ok := got["metadata"].(map[string]any); !ok {
		t.Fatalf("metadata should be sent as an object, got %v", got["metadata"])
	}
}

func TestTheCallbackVerifiesThePayment(t *testing.T) {
	base, _ := fakePaystack(t)
	app := newApp(t, paystack.New(), env(base))

	app.Get("/payment/callback?trxref=paid&reference=paid").AssertOK().AssertSee("paid paid")
	app.Get("/payment/callback?trxref=bogus").AssertStatus(http.StatusPaymentRequired)
}

func TestTheWebhookChecksTheSignature(t *testing.T) {
	base, _ := fakePaystack(t)
	var received *client.Event
	app := newApp(t, paystack.New(func(cfg *paystack.Config) {
		cfg.OnWebhook = func(ctx context.Context, event *client.Event) error {
			received = event
			return nil
		}
	}), env(base))

	body := []byte(`{"event":"charge.success","data":{"reference":"paid"}}`)

	app.WithHeader(client.SignatureHeader, client.Sign(body, "wrong")).
		PostBody("/paystack/webhook", "application/json", body).
		AssertUnauthorized()
	if received != nil {
		t.Fatal("an unsigned webhook reached OnWebhook")
	}

	app.WithHeader(client.SignatureHeader, client.Sign(body, secret)).
		PostBody("/paystack/webhook", "application/json", body).
		AssertOK()
	if received == nil || received.Event != "charge.success" {
		t.Fatalf("received %v", received)
	}
}

func TestTheWebhookRouteIsOffWithoutAHandler(t *testing.T) {
	base, _ := fakePaystack(t)
	app := newApp(t, paystack.New(), env(base))

	body := []byte(`{}`)
	app.WithHeader(client.SignatureHeader, client.Sign(body, secret)).
		PostBody("/paystack/webhook", "application/json", body).
		AssertStatus(http.StatusNotFound)
}

func TestConfigureOverridesTheEnvironment(t *testing.T) {
	base, _ := fakePaystack(t)
	pkg := paystack.New(func(cfg *paystack.Config) { cfg.WebhookPath = "hooks/paystack" })
	newApp(t, pkg, env(base))

	if pkg.Config().WebhookPath != "/hooks/paystack" || pkg.Config().PublicKey != "pk_test_123" {
		t.Fatalf("config = %+v", pkg.Config())
	}
}

func TestAMissingSecretKeyStopsTheApplication(t *testing.T) {
	_, err := laravel.New(laravel.Options{
		Config:   laraveltest.Config(),
		Env:      config.NewEnv(nil),
		Packages: []laravel.Package{paystack.New()},
	})
	if err == nil || !strings.Contains(err.Error(), "PAYSTACK_SECRET_KEY") {
		t.Fatalf("got %v, want an error naming PAYSTACK_SECRET_KEY", err)
	}
}

func TestVerificationErrorRendersAs402(t *testing.T) {
	var status interface{ StatusCode() int }
	if !errors.As(error(&client.VerificationError{}), &status) || status.StatusCode() != http.StatusPaymentRequired {
		t.Fatal("VerificationError should carry 402")
	}
}
