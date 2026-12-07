// Package paystack brings Paystack payments to Laravel Go. It is a port of
// unicodeveloper/laravel-paystack for PHP.
//
// Install it in bootstrap/app.go:
//
//	laravel.Options{
//		Packages: []laravel.Package{paystack.New()},
//	}
//
// Then use it from any handler, job, or command through its context:
//
//	func Pay(r *web.Request) *web.Response {
//		return paystack.From(r).RedirectNow(r)
//	}
//
// The Paystack API calls themselves live in the client subpackage, which
// has no dependencies and also works outside Laravel. Every client method is
// available on the value [From] returns.
package paystack

import (
	"context"
	"errors"
	"html/template"
	"net/http"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"

	"github.com/PrevailExcel/laravel-go-paystack/client"
)

// Config is the package's settings. Each one is read from the environment,
// then the functions given to [New] may change it.
type Config struct {
	// PublicKey is your Paystack public key, for Paystack Inline on the
	// frontend. PAYSTACK_PUBLIC_KEY sets it.
	PublicKey string
	// SecretKey is your Paystack secret key. PAYSTACK_SECRET_KEY sets it,
	// and the application won't start without it.
	SecretKey string
	// PaymentURL is Paystack's API base URL. PAYSTACK_PAYMENT_URL sets it,
	// and it defaults to https://api.paystack.co.
	PaymentURL string
	// MerchantEmail is your merchant email address. MERCHANT_EMAIL sets it.
	MerchantEmail string

	// WebhookPath is where Paystack posts webhooks. PAYSTACK_WEBHOOK_PATH
	// sets it, and it defaults to /paystack/webhook. The route is only
	// registered when OnWebhook is set.
	WebhookPath string
	// OnWebhook receives each webhook event whose signature checks out.
	// Returning an error answers Paystack with a 500, so Paystack retries.
	OnWebhook func(ctx context.Context, event *client.Event) error

	// HTTPClient sends the API requests. It defaults to a client with a
	// 30-second timeout.
	HTTPClient *http.Client
}

// Paystack is the package and the service handlers resolve with [From].
// It embeds *client.Client, so every Paystack API call is a method on it.
// It holds no per-request state, so one value serves every goroutine.
type Paystack struct {
	*client.Client

	configure []func(cfg *Config)
	cfg       Config
}

// New returns the package. Each configure function changes the settings
// that the package read from the environment:
//
//	paystack.New(func(cfg *paystack.Config) {
//		cfg.OnWebhook = listeners.Paystack
//	})
func New(configure ...func(cfg *Config)) *Paystack {
	return &Paystack{configure: configure}
}

// From returns the Paystack service the application in ctx installed. It
// panics if the package isn't listed in bootstrap.Options.
func From(ctx context.Context) *Paystack {
	return laravel.ServicesOf[*Paystack](ctx)
}

// Config returns the package's final settings.
func (p *Paystack) Config() Config {
	return p.cfg
}

// Register installs the package in an application.
func (p *Paystack) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := Config{
		PublicKey:     env.String("PAYSTACK_PUBLIC_KEY", ""),
		SecretKey:     env.String("PAYSTACK_SECRET_KEY", ""),
		PaymentURL:    env.String("PAYSTACK_PAYMENT_URL", client.DefaultBaseURL),
		MerchantEmail: env.String("MERCHANT_EMAIL", ""),
		WebhookPath:   env.String("PAYSTACK_WEBHOOK_PATH", "/paystack/webhook"),
	}
	for _, change := range p.configure {
		change(&cfg)
	}

	if cfg.SecretKey == "" {
		return errors.New("paystack: set PAYSTACK_SECRET_KEY in .env to your secret key from the Paystack dashboard")
	}
	if !strings.HasPrefix(cfg.WebhookPath, "/") {
		cfg.WebhookPath = "/" + cfg.WebhookPath
	}

	// Register may run more than once, so assign rather than append.
	p.cfg = cfg
	p.Client = client.New(cfg.SecretKey,
		client.WithBaseURL(cfg.PaymentURL),
		client.WithHTTPClient(cfg.HTTPClient),
	)

	app.Services(p)

	// {{ paystackRef }} replaces {{ Paystack::genTranxRef() }} and
	// {{ paystackKey }} gives the public key, for Paystack Inline.
	app.ViewFuncs(func(ctx context.Context) template.FuncMap {
		return template.FuncMap{
			"paystackRef": client.GenTranxRef,
			"paystackKey": func() string { return p.cfg.PublicKey },
		}
	})

	if cfg.OnWebhook != nil {
		app.Bare(func(route *routing.Router, _ *config.Config) {
			route.Post(cfg.WebhookPath, p.HandleWebhook).Name("paystack.webhook")
		})
	}

	return nil
}

// GenTranxRef returns a unique 25-character transaction reference.
func (p *Paystack) GenTranxRef() string {
	return client.GenTranxRef()
}
