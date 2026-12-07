package client_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PrevailExcel/laravel-go-paystack/client"
)

type captured struct {
	method, path, query, auth string
	body                      map[string]any
}

// fake starts a Paystack stand-in that answers every call with status and
// reply, recording the last request.
func fake(t *testing.T, status int, reply string) (*client.Client, *captured) {
	t.Helper()
	got := &captured{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.method, got.path, got.query = r.Method, r.URL.Path, r.URL.RawQuery
		got.auth = r.Header.Get("Authorization")
		raw, _ := io.ReadAll(r.Body)
		got.body = nil
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &got.body)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, reply)
	}))
	t.Cleanup(srv.Close)

	return client.New("sk_test_123", client.WithBaseURL(srv.URL)), got
}

const initReply = `{"status":true,"message":"Authorization URL created","data":{"authorization_url":"https://checkout.paystack.com/abc","access_code":"abc","reference":"ref1"}}`

func TestInitializeMultipliesQuantityAndDefaultsCurrency(t *testing.T) {
	c, got := fake(t, 200, initReply)

	url, err := c.GetAuthorizationURL(context.Background(), client.PaymentRequest{
		Amount: 5000, Quantity: 3, Email: "a@b.co", Metadata: map[string]any{"cart_id": 2},
	})
	if err != nil {
		t.Fatal(err)
	}
	if url != "https://checkout.paystack.com/abc" {
		t.Fatalf("url = %q", url)
	}
	if got.method != "POST" || got.path != "/transaction/initialize" {
		t.Fatalf("hit %s %s", got.method, got.path)
	}
	if got.auth != "Bearer sk_test_123" {
		t.Fatalf("auth = %q", got.auth)
	}
	if got.body["amount"].(float64) != 15000 || got.body["currency"] != "NGN" {
		t.Fatalf("body = %v", got.body)
	}
	if _, sent := got.body["quantity"]; sent {
		t.Fatal("quantity must not be sent to Paystack")
	}
	if _, sent := got.body["plan"]; sent {
		t.Fatal("empty fields must be left out")
	}
}

func TestAccessCode(t *testing.T) {
	c, _ := fake(t, 200, initReply)
	code, err := c.GetAccessCode(context.Background(), client.PaymentRequest{Amount: 100, Email: "a@b.co"})
	if err != nil || code != "abc" {
		t.Fatalf("code = %q, err = %v", code, err)
	}
}

func TestVerification(t *testing.T) {
	cases := []struct {
		name   string
		status int
		reply  string
		valid  bool
	}{
		{"paid", 200, `{"status":true,"message":"Verification successful","data":{"status":"success","reference":"r"}}`, true},
		{"abandoned", 200, `{"status":true,"message":"Verification successful","data":{"status":"abandoned","reference":"r"}}`, false},
		{"unknown reference", 400, `{"status":false,"message":"Transaction reference not found"}`, false},
		{"invalid reference", 200, `{"status":false,"message":"Invalid transaction reference"}`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, got := fake(t, tc.status, tc.reply)
			ok, err := c.IsTransactionVerificationValid(context.Background(), "r/1")
			if err != nil {
				t.Fatal(err)
			}
			if ok != tc.valid {
				t.Fatalf("valid = %v, want %v", ok, tc.valid)
			}
			if got.path != "/transaction/verify/r/1" && got.path != "/transaction/verify/r%2F1" {
				t.Fatalf("path = %q", got.path)
			}

			_, err = c.GetPaymentData(context.Background(), "r/1")
			if tc.valid && err != nil {
				t.Fatal(err)
			}
			if !tc.valid && !errors.Is(err, client.ErrVerificationFailed) {
				t.Fatalf("err = %v, want ErrVerificationFailed", err)
			}
		})
	}
}

func TestServerErrorIsNotAFailedPayment(t *testing.T) {
	c, _ := fake(t, 502, `{"status":false,"message":"Bad gateway"}`)
	_, err := c.IsTransactionVerificationValid(context.Background(), "r")
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 502 {
		t.Fatalf("err = %v, want a 502 APIError", err)
	}
}

func TestEmptyReferenceFailsWithoutACall(t *testing.T) {
	c, got := fake(t, 200, `{}`)
	if _, err := c.GetPaymentData(context.Background(), ""); !errors.Is(err, client.ErrVerificationFailed) {
		t.Fatalf("err = %v", err)
	}
	if got.path != "" {
		t.Fatal("no request should be made")
	}
}

func TestListsReturnData(t *testing.T) {
	c, got := fake(t, 200, `{"status":true,"message":"ok","data":[{"id":1},{"id":2}],"meta":{"total":2}}`)
	ctx := context.Background()

	checks := []struct {
		path string
		call func() ([]map[string]any, error)
	}{
		{"/customer", func() ([]map[string]any, error) { return c.GetAllCustomers(ctx) }},
		{"/plan", func() ([]map[string]any, error) { return c.GetAllPlans(ctx) }},
		{"/transaction", func() ([]map[string]any, error) { return c.GetAllTransactions(ctx) }},
		{"/subscription", func() ([]map[string]any, error) { return c.GetAllSubscriptions(ctx) }},
	}
	for _, check := range checks {
		list, err := check.call()
		if err != nil || len(list) != 2 || got.path != check.path {
			t.Fatalf("%s: list = %v, err = %v, path = %s", check.path, list, err, got.path)
		}
	}

	if _, err := c.GetCustomerSubscriptions(ctx, 42); err != nil || got.query != "customer=42" {
		t.Fatalf("query = %q, err = %v", got.query, err)
	}
	if _, err := c.GetPlanSubscriptions(ctx, 7); err != nil || got.query != "plan=7" {
		t.Fatalf("query = %q, err = %v", got.query, err)
	}
}

func TestResourceEndpoints(t *testing.T) {
	c, got := fake(t, 200, `{"status":true,"message":"ok","data":{"id":1}}`)
	ctx := context.Background()
	yes := true

	calls := []struct {
		method, path, query string
		call                func() (*client.Response, error)
	}{
		{"POST", "/customer", "", func() (*client.Response, error) {
			return c.CreateCustomer(ctx, client.CustomerParams{Email: "a@b.co", FirstName: "Ada"})
		}},
		{"GET", "/customer/CUS_1", "", func() (*client.Response, error) { return c.FetchCustomer(ctx, "CUS_1") }},
		{"PUT", "/customer/CUS_1", "", func() (*client.Response, error) {
			return c.UpdateCustomer(ctx, "CUS_1", client.CustomerParams{Phone: "080"})
		}},
		{"POST", "/plan", "", func() (*client.Response, error) {
			return c.CreatePlan(ctx, client.PlanParams{Name: "Pro", Amount: 500000, Interval: "monthly", SendSMS: &yes})
		}},
		{"GET", "/plan/PLN_1", "", func() (*client.Response, error) { return c.FetchPlan(ctx, "PLN_1") }},
		{"PUT", "/plan/PLN_1", "", func() (*client.Response, error) { return c.UpdatePlan(ctx, "PLN_1", client.PlanParams{Name: "Pro+"}) }},
		{"POST", "/subscription", "", func() (*client.Response, error) {
			return c.CreateSubscription(ctx, client.SubscriptionParams{Customer: "CUS_1", Plan: "PLN_1"})
		}},
		{"POST", "/subscription/enable", "", func() (*client.Response, error) {
			return c.EnableSubscription(ctx, client.SubscriptionToken{Code: "SUB_1", Token: "t"})
		}},
		{"POST", "/subscription/disable", "", func() (*client.Response, error) {
			return c.DisableSubscription(ctx, client.SubscriptionToken{Code: "SUB_1", Token: "t"})
		}},
		{"GET", "/subscription/SUB_1", "", func() (*client.Response, error) { return c.FetchSubscription(ctx, "SUB_1") }},
		{"POST", "/page", "", func() (*client.Response, error) { return c.CreatePage(ctx, client.PageParams{Name: "Gift"}) }},
		{"GET", "/page", "", func() (*client.Response, error) { return c.GetAllPages(ctx) }},
		{"GET", "/page/gift", "", func() (*client.Response, error) { return c.FetchPage(ctx, "gift") }},
		{"PUT", "/page/gift", "", func() (*client.Response, error) { return c.UpdatePage(ctx, "gift", client.PageParams{Amount: 100}) }},
		{"POST", "/subaccount", "", func() (*client.Response, error) {
			return c.CreateSubAccount(ctx, client.SubAccountParams{BusinessName: "Shop", SettlementBank: "058", AccountNumber: "0123456789", PercentageCharge: 10})
		}},
		{"GET", "/subaccount/ACCT_1", "", func() (*client.Response, error) { return c.FetchSubAccount(ctx, "ACCT_1") }},
		{"GET", "/subaccount", "page=2&perPage=20", func() (*client.Response, error) { return c.ListSubAccounts(ctx, 20, 2) }},
		{"PUT", "/subaccount/ACCT_1", "", func() (*client.Response, error) {
			return c.UpdateSubAccount(ctx, "ACCT_1", client.SubAccountParams{Description: "x"})
		}},
		{"GET", "/bank", "country=nigeria&perPage=50&use_cursor=false", func() (*client.Response, error) {
			return c.GetBanks(ctx, client.BankParams{})
		}},
		{"GET", "/bank/resolve", "account_number=0123456789&bank_code=058", func() (*client.Response, error) {
			return c.ConfirmAccount(ctx, "0123456789", "058")
		}},
		{"GET", "/transaction/export", "from=2026-01-01&settled=true", func() (*client.Response, error) {
			return c.ExportTransactions(ctx, client.ExportParams{From: "2026-01-01", Settled: &yes})
		}},
	}
	for _, call := range calls {
		res, err := call.call()
		if err != nil {
			t.Fatalf("%s %s: %v", call.method, call.path, err)
		}
		if got.method != call.method || got.path != call.path || got.query != call.query {
			t.Fatalf("want %s %s?%s, hit %s %s?%s", call.method, call.path, call.query, got.method, got.path, got.query)
		}
		if res.Map()["id"].(float64) != 1 {
			t.Fatalf("%s: data = %s", call.path, res.Data)
		}
	}
}

func TestAPIErrorCarriesResponse(t *testing.T) {
	c, _ := fake(t, 401, `{"status":false,"message":"Invalid key"}`)
	_, err := c.FetchPlan(context.Background(), "x")
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) || apiErr.Message != "Invalid key" || apiErr.Response.Status {
		t.Fatalf("err = %#v", err)
	}
	if !strings.Contains(err.Error(), "Invalid key") {
		t.Fatalf("message = %q", err.Error())
	}
}

func TestGenTranxRef(t *testing.T) {
	seen := map[string]bool{}
	for range 1000 {
		ref := client.GenTranxRef()
		if len(ref) != 25 {
			t.Fatalf("len = %d", len(ref))
		}
		for _, ch := range ref {
			if !strings.ContainsRune(client.PoolAlnum, ch) {
				t.Fatalf("unexpected %q in %q", ch, ref)
			}
		}
		if seen[ref] {
			t.Fatalf("duplicate %q", ref)
		}
		seen[ref] = true
	}
	if got := client.GenerateReference(8, client.PoolNumeric); len(got) != 8 || strings.Trim(got, client.PoolNumeric) != "" {
		t.Fatalf("numeric = %q", got)
	}
}

func TestWebhookSignature(t *testing.T) {
	body := []byte(`{"event":"charge.success","data":{"reference":"r1","status":"success"}}`)
	sig := client.Sign(body, "sk_test_123")

	event, err := client.ParseWebhook(body, sig, "sk_test_123")
	if err != nil || event.Event != "charge.success" {
		t.Fatalf("event = %v, err = %v", event, err)
	}
	var tx client.Transaction
	if err := event.Decode(&tx); err != nil || tx.Reference != "r1" {
		t.Fatalf("tx = %+v, err = %v", tx, err)
	}

	for _, bad := range []string{"", "zz", client.Sign(body, "other")} {
		if _, err := client.ParseWebhook(body, bad, "sk_test_123"); !errors.Is(err, client.ErrInvalidSignature) {
			t.Fatalf("signature %q: err = %v", bad, err)
		}
	}
}
