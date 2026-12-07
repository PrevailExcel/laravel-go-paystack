// Package client is a framework-agnostic Paystack API client. It has no
// dependency outside the Go standard library, so it works in any Go program.
// The root package wraps it as a Laravel Go package.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// DefaultBaseURL is Paystack's API endpoint.
const DefaultBaseURL = "https://api.paystack.co"

// Client talks to the Paystack API. A Client is safe for concurrent use by
// multiple goroutines: it holds no per-request state.
type Client struct {
	secretKey  string
	baseURL    string
	httpClient *http.Client
}

// Option changes how a Client is built.
type Option func(c *Client)

// WithBaseURL points the client at another base URL, such as a test server.
func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		if baseURL != "" {
			c.baseURL = strings.TrimRight(baseURL, "/")
		}
	}
}

// WithHTTPClient sets the *http.Client used for requests.
func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) {
		if hc != nil {
			c.httpClient = hc
		}
	}
}

// New returns a Client that authenticates with secretKey.
func New(secretKey string, options ...Option) *Client {
	c := &Client{
		secretKey:  secretKey,
		baseURL:    DefaultBaseURL,
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
	for _, option := range options {
		option(c)
	}

	return c
}

// Response is Paystack's standard response envelope. Data is kept raw so
// you can decode it into the shape you need with [Response.Decode].
type Response struct {
	Status  bool            `json:"status"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
	Meta    json.RawMessage `json:"meta,omitempty"`

	// StatusCode is the HTTP status code Paystack answered with.
	StatusCode int `json:"-"`
}

// Decode unmarshals the response's data into v.
func (r *Response) Decode(v any) error {
	if len(r.Data) == 0 || string(r.Data) == "null" {
		return fmt.Errorf("paystack: the response has no data to decode")
	}

	return json.Unmarshal(r.Data, v)
}

// Map returns the response's data as a map, the way the PHP package's
// getResponse()['data'] did. It returns nil when data isn't an object.
func (r *Response) Map() map[string]any {
	var m map[string]any
	_ = json.Unmarshal(r.Data, &m)

	return m
}

// List returns the response's data as a list of objects, for list endpoints.
func (r *Response) List() []map[string]any {
	var list []map[string]any
	_ = json.Unmarshal(r.Data, &list)

	return list
}

// do sends a request and decodes Paystack's envelope. A non-2xx answer
// returns an *APIError that still carries the decoded response.
func (c *Client) do(ctx context.Context, method, path string, query url.Values, body any) (*Response, error) {
	if method == "" {
		return nil, ErrEmptyMethod
	}

	endpoint := c.baseURL + path
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}

	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("paystack: encoding the request body: %w", err)
		}
		reader = bytes.NewReader(payload)
	}

	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return nil, fmt.Errorf("paystack: building the request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.secretKey)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	res, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("paystack: %s %s: %w", method, path, err)
	}
	defer res.Body.Close()

	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, fmt.Errorf("paystack: reading the response: %w", err)
	}

	out := &Response{StatusCode: res.StatusCode}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return nil, fmt.Errorf("paystack: decoding the response (HTTP %d): %w", res.StatusCode, err)
		}
	}

	if res.StatusCode < 200 || res.StatusCode > 299 {
		return out, &APIError{StatusCode: res.StatusCode, Message: out.Message, Response: out}
	}

	return out, nil
}

func (c *Client) get(ctx context.Context, path string, query url.Values) (*Response, error) {
	return c.do(ctx, http.MethodGet, path, query, nil)
}

func (c *Client) post(ctx context.Context, path string, body any) (*Response, error) {
	return c.do(ctx, http.MethodPost, path, nil, body)
}

func (c *Client) put(ctx context.Context, path string, body any) (*Response, error) {
	return c.do(ctx, http.MethodPut, path, nil, body)
}

// segment escapes a value used as a single URL path segment.
func segment(value string) string {
	return url.PathEscape(value)
}

// Pagination selects a page of a list endpoint. Zero values are left out.
type Pagination struct {
	PerPage int
	Page    int
}

func (p Pagination) values() url.Values {
	q := url.Values{}
	if p.PerPage > 0 {
		q.Set("perPage", fmt.Sprint(p.PerPage))
	}
	if p.Page > 0 {
		q.Set("page", fmt.Sprint(p.Page))
	}

	return q
}
