package client

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
)

// ----- Customers -----

// CustomerParams creates or updates a customer.
type CustomerParams struct {
	Email     string `json:"email,omitempty"`
	FirstName string `json:"first_name,omitempty"`
	LastName  string `json:"last_name,omitempty"`
	Phone     string `json:"phone,omitempty"`
	// Metadata holds key/value pairs, the PHP package's additional_info.
	Metadata any `json:"metadata,omitempty"`
}

// GetAllCustomers returns the customers who have paid on your integration.
func (c *Client) GetAllCustomers(ctx context.Context) ([]map[string]any, error) {
	res, err := c.get(ctx, "/customer", nil)
	if err != nil {
		return nil, err
	}

	return res.List(), nil
}

// CreateCustomer creates a customer.
func (c *Client) CreateCustomer(ctx context.Context, params CustomerParams) (*Response, error) {
	return c.post(ctx, "/customer", params)
}

// FetchCustomer fetches a customer by email, code, or ID.
func (c *Client) FetchCustomer(ctx context.Context, customer string) (*Response, error) {
	return c.get(ctx, "/customer/"+segment(customer), nil)
}

// UpdateCustomer updates a customer by code or ID.
func (c *Client) UpdateCustomer(ctx context.Context, customer string, params CustomerParams) (*Response, error) {
	return c.put(ctx, "/customer/"+segment(customer), params)
}

// ----- Plans -----

// PlanParams creates or updates a plan. Amount is in the currency's subunit.
// Interval is hourly, daily, weekly, monthly, quarterly, biannually, or annually.
type PlanParams struct {
	Name         string `json:"name,omitempty"`
	Description  string `json:"description,omitempty"`
	Amount       int64  `json:"amount,omitempty"`
	Interval     string `json:"interval,omitempty"`
	SendInvoices *bool  `json:"send_invoices,omitempty"`
	SendSMS      *bool  `json:"send_sms,omitempty"`
	Currency     string `json:"currency,omitempty"`
	InvoiceLimit int    `json:"invoice_limit,omitempty"`
}

// GetAllPlans returns your plans.
func (c *Client) GetAllPlans(ctx context.Context) ([]map[string]any, error) {
	res, err := c.get(ctx, "/plan", nil)
	if err != nil {
		return nil, err
	}

	return res.List(), nil
}

// CreatePlan creates a plan.
func (c *Client) CreatePlan(ctx context.Context, params PlanParams) (*Response, error) {
	return c.post(ctx, "/plan", params)
}

// FetchPlan fetches a plan by ID or code.
func (c *Client) FetchPlan(ctx context.Context, plan string) (*Response, error) {
	return c.get(ctx, "/plan/"+segment(plan), nil)
}

// UpdatePlan updates a plan by ID or code.
func (c *Client) UpdatePlan(ctx context.Context, plan string, params PlanParams) (*Response, error) {
	return c.put(ctx, "/plan/"+segment(plan), params)
}

// ----- Subscriptions -----

// SubscriptionParams subscribes a customer to a plan.
type SubscriptionParams struct {
	// Customer is the customer's email or code.
	Customer      string `json:"customer"`
	Plan          string `json:"plan"`
	Authorization string `json:"authorization,omitempty"`
	StartDate     string `json:"start_date,omitempty"`
}

// SubscriptionToken enables or disables a subscription.
type SubscriptionToken struct {
	Code  string `json:"code"`
	Token string `json:"token"`
}

// CreateSubscription subscribes a customer to a plan.
func (c *Client) CreateSubscription(ctx context.Context, params SubscriptionParams) (*Response, error) {
	return c.post(ctx, "/subscription", params)
}

// GetAllSubscriptions returns every subscription.
func (c *Client) GetAllSubscriptions(ctx context.Context) ([]map[string]any, error) {
	return c.subscriptions(ctx, nil)
}

// GetCustomerSubscriptions returns a customer's subscriptions by customer ID.
func (c *Client) GetCustomerSubscriptions(ctx context.Context, customerID int64) ([]map[string]any, error) {
	return c.subscriptions(ctx, url.Values{"customer": {strconv.FormatInt(customerID, 10)}})
}

// GetPlanSubscriptions returns a plan's subscriptions by plan ID.
func (c *Client) GetPlanSubscriptions(ctx context.Context, planID int64) ([]map[string]any, error) {
	return c.subscriptions(ctx, url.Values{"plan": {strconv.FormatInt(planID, 10)}})
}

func (c *Client) subscriptions(ctx context.Context, q url.Values) ([]map[string]any, error) {
	res, err := c.get(ctx, "/subscription", q)
	if err != nil {
		return nil, err
	}

	return res.List(), nil
}

// EnableSubscription enables a subscription with its code and email token.
func (c *Client) EnableSubscription(ctx context.Context, params SubscriptionToken) (*Response, error) {
	return c.post(ctx, "/subscription/enable", params)
}

// DisableSubscription disables a subscription with its code and email token.
func (c *Client) DisableSubscription(ctx context.Context, params SubscriptionToken) (*Response, error) {
	return c.post(ctx, "/subscription/disable", params)
}

// FetchSubscription fetches a subscription by ID or code.
func (c *Client) FetchSubscription(ctx context.Context, subscription string) (*Response, error) {
	return c.get(ctx, "/subscription/"+segment(subscription), nil)
}

// ----- Payment pages -----

// PageParams creates or updates a payment page. Amount is optional; leave
// it zero to let the customer choose.
type PageParams struct {
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
	Amount      int64  `json:"amount,omitempty"`
	Slug        string `json:"slug,omitempty"`
	RedirectURL string `json:"redirect_url,omitempty"`
}

// CreatePage creates a payment page you can share by its slug.
func (c *Client) CreatePage(ctx context.Context, params PageParams) (*Response, error) {
	return c.post(ctx, "/page", params)
}

// GetAllPages returns your payment pages.
func (c *Client) GetAllPages(ctx context.Context) (*Response, error) {
	return c.get(ctx, "/page", nil)
}

// FetchPage fetches a page by ID or slug.
func (c *Client) FetchPage(ctx context.Context, page string) (*Response, error) {
	return c.get(ctx, "/page/"+segment(page), nil)
}

// UpdatePage updates a page by ID or slug.
func (c *Client) UpdatePage(ctx context.Context, page string, params PageParams) (*Response, error) {
	return c.put(ctx, "/page/"+segment(page), params)
}

// ----- Subaccounts -----

// SubAccountParams creates or updates a subaccount for split payments.
// BusinessName, SettlementBank, AccountNumber, and PercentageCharge are
// required on create.
type SubAccountParams struct {
	BusinessName        string  `json:"business_name,omitempty"`
	SettlementBank      string  `json:"settlement_bank,omitempty"`
	AccountNumber       string  `json:"account_number,omitempty"`
	PercentageCharge    float64 `json:"percentage_charge,omitempty"`
	Description         string  `json:"description,omitempty"`
	PrimaryContactEmail string  `json:"primary_contact_email,omitempty"`
	PrimaryContactName  string  `json:"primary_contact_name,omitempty"`
	PrimaryContactPhone string  `json:"primary_contact_phone,omitempty"`
	Metadata            any     `json:"metadata,omitempty"`
	// SettlementSchedule is auto, weekly, monthly, or manual.
	SettlementSchedule string `json:"settlement_schedule,omitempty"`
}

// CreateSubAccount creates a subaccount.
func (c *Client) CreateSubAccount(ctx context.Context, params SubAccountParams) (*Response, error) {
	return c.post(ctx, "/subaccount", params)
}

// FetchSubAccount fetches a subaccount by ID or code.
func (c *Client) FetchSubAccount(ctx context.Context, subaccount string) (*Response, error) {
	return c.get(ctx, "/subaccount/"+segment(subaccount), nil)
}

// ListSubAccounts lists subaccounts, one page at a time.
func (c *Client) ListSubAccounts(ctx context.Context, perPage, page int) (*Response, error) {
	return c.get(ctx, "/subaccount", Pagination{PerPage: perPage, Page: page}.values())
}

// UpdateSubAccount updates a subaccount by ID or code.
func (c *Client) UpdateSubAccount(ctx context.Context, subaccount string, params SubAccountParams) (*Response, error) {
	return c.put(ctx, "/subaccount/"+segment(subaccount), params)
}

// ----- Banks -----

// BankParams filters the list of banks. Country defaults to nigeria and
// PerPage to 50, as in the PHP package.
type BankParams struct {
	Country   string
	PerPage   int
	UseCursor bool
	Currency  string
}

// GetBanks lists the banks Paystack supports in a country.
func (c *Client) GetBanks(ctx context.Context, params BankParams) (*Response, error) {
	if params.Country == "" {
		params.Country = "nigeria"
	}
	if params.PerPage <= 0 {
		params.PerPage = 50
	}

	q := url.Values{
		"country":    {params.Country},
		"perPage":    {fmt.Sprint(params.PerPage)},
		"use_cursor": {strconv.FormatBool(params.UseCursor)},
	}
	if params.Currency != "" {
		q.Set("currency", params.Currency)
	}

	return c.get(ctx, "/bank", q)
}

// ConfirmAccount resolves an account number at a bank, to confirm it belongs
// to the right customer. Get bank codes from [Client.GetBanks].
func (c *Client) ConfirmAccount(ctx context.Context, accountNumber, bankCode string) (*Response, error) {
	return c.get(ctx, "/bank/resolve", url.Values{
		"account_number": {accountNumber},
		"bank_code":      {bankCode},
	})
}
