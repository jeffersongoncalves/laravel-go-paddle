// Package paddle is a Paddle Billing API client for Laravel for Go: products, prices, customers,
// subscriptions, transactions, discounts, adjustments, events, notifications, and webhook
// signature verification.
package paddle

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/httpclient"
)

// Config is the client config, read from PADDLE_* env vars.
type Config struct {
	// APIKey (PADDLE_API_KEY) is sent as a bearer token.
	APIKey string
	// BaseURL (PADDLE_BASE_URL); else https://sandbox-api.paddle.com when PADDLE_SANDBOX=true,
	// https://api.paddle.com otherwise.
	BaseURL string
	// WebhookSecret (PADDLE_WEBHOOK_SECRET) is the notification destination secret.
	WebhookSecret string
	// DefaultPerPage (PADDLE_DEFAULT_PER_PAGE), default 50.
	DefaultPerPage int
}

// DefaultConfig is the config without env vars.
func DefaultConfig() Config {
	return Config{BaseURL: "https://api.paddle.com", DefaultPerPage: 50}
}

var (
	// ErrInvalidArgument matches every "a required attribute is missing" error; nothing was sent.
	ErrInvalidArgument = errors.New("invalid Paddle argument")
	// ErrMissingWebhookSecret is returned by VerifyWebhook when no secret is configured.
	ErrMissingWebhookSecret = errors.New("No Paddle webhook secret configured. Set PADDLE_WEBHOOK_SECRET.")
)

type argumentError string

func (e argumentError) Error() string      { return string(e) }
func (argumentError) Is(target error) bool { return target == ErrInvalidArgument }

// APIError is a call Paddle refused: error.detail (or error.code), the error.code, the HTTP
// status and the whole body.
type APIError struct {
	Status  int
	Code    string
	Message string
	Body    map[string]any
}

func (e *APIError) Error() string { return e.Message }

// Client is the package and the client.
type Client struct {
	configure []func(cfg *Config)
	config    Config
}

// New returns the package. configure runs after the env vars.
func New(configure ...func(cfg *Config)) *Client {
	c := &Client{configure: configure, config: DefaultConfig()}
	for _, f := range configure {
		f(&c.config)
	}
	return c
}

// WithConfig returns a client for cfg, without the package's env reading.
func WithConfig(cfg Config) *Client { return &Client{config: cfg} }

// Register reads PADDLE_* and installs the client.
func (c *Client) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := DefaultConfig()
	if env.Bool("PADDLE_SANDBOX", false) {
		cfg.BaseURL = "https://sandbox-api.paddle.com"
	}
	cfg.APIKey = env.String("PADDLE_API_KEY", "")
	cfg.BaseURL = env.String("PADDLE_BASE_URL", cfg.BaseURL)
	cfg.WebhookSecret = env.String("PADDLE_WEBHOOK_SECRET", "")
	cfg.DefaultPerPage = env.Int("PADDLE_DEFAULT_PER_PAGE", cfg.DefaultPerPage)
	for _, f := range c.configure {
		f(&cfg)
	}
	c.config = cfg
	app.Services(c)
	return nil
}

// From resolves the registered client.
func From(ctx context.Context) *Client { return laravel.ServicesOf[*Client](ctx) }

func (c *Client) send(ctx context.Context, method, path string, query url.Values, body any) (map[string]any, error) {
	req := httpclient.BaseURL(strings.TrimRight(c.config.BaseURL, "/")).Token(c.config.APIKey).AcceptJSON()
	if len(query) > 0 {
		req = req.Query(query)
	}
	if body != nil {
		req = req.JSON(body)
	}
	res, err := req.Send(ctx, method, path)
	if err != nil {
		return nil, err
	}
	data, _ := res.JSON[map[string]any]()
	if res.Failed() {
		e, _ := data["error"].(map[string]any)
		code, _ := e["code"].(string)
		message, _ := e["detail"].(string)
		if message == "" {
			message = code
		}
		if message == "" {
			message = fmt.Sprintf("Paddle API error (HTTP %d).", res.Status)
		}
		return nil, &APIError{Status: res.Status, Code: code, Message: message, Body: data}
	}
	return data, nil
}

// Get sends a GET to any path with query params (status, after, include, customer_id, ...).
func (c *Client) Get(ctx context.Context, path string, params url.Values) (map[string]any, error) {
	return c.send(ctx, http.MethodGet, path, params, nil)
}

// Post sends a POST with a JSON body.
func (c *Client) Post(ctx context.Context, path string, body any) (map[string]any, error) {
	return c.send(ctx, http.MethodPost, path, nil, body)
}

// Patch sends a PATCH with a JSON body.
func (c *Client) Patch(ctx context.Context, path string, body any) (map[string]any, error) {
	return c.send(ctx, http.MethodPatch, path, nil, body)
}

func (c *Client) Products() Resource      { return Resource{c, "/products"} }
func (c *Client) Prices() Resource        { return Resource{c, "/prices"} }
func (c *Client) Customers() Resource     { return Resource{c, "/customers"} }
func (c *Client) Subscriptions() Resource { return Resource{c, "/subscriptions"} }
func (c *Client) Transactions() Resource  { return Resource{c, "/transactions"} }
func (c *Client) Discounts() Resource     { return Resource{c, "/discounts"} }
func (c *Client) Adjustments() Resource   { return Resource{c, "/adjustments"} }
func (c *Client) Events() Resource        { return Resource{c, "/events"} }
func (c *Client) Notifications() Resource { return Resource{c, "/notifications"} }

// CreatePrice creates a price for a product; amount in the currency's lowest unit ("1000" =
// $10.00).
func (c *Client) CreatePrice(ctx context.Context, productID, amount, currencyCode, description string) (map[string]any, error) {
	return c.Prices().Create(ctx, map[string]any{
		"product_id":  productID,
		"description": description,
		"unit_price":  map[string]any{"amount": amount, "currency_code": currencyCode},
	})
}

func (c *Client) CustomerCreditBalances(ctx context.Context, id string) (map[string]any, error) {
	return c.Get(ctx, "/customers/"+id+"/credit-balances", nil)
}

// CancelSubscription cancels; effectiveFrom is next_billing_period or immediately.
func (c *Client) CancelSubscription(ctx context.Context, id, effectiveFrom string) (map[string]any, error) {
	return c.Post(ctx, "/subscriptions/"+id+"/cancel", map[string]any{"effective_from": effectiveFrom})
}

// PauseSubscription pauses, until resumeAt when it is not empty.
func (c *Client) PauseSubscription(ctx context.Context, id, resumeAt string) (map[string]any, error) {
	body := map[string]any{}
	if resumeAt != "" {
		body["resume_at"] = resumeAt
	}
	return c.Post(ctx, "/subscriptions/"+id+"/pause", body)
}

func (c *Client) ResumeSubscription(ctx context.Context, id, effectiveFrom string) (map[string]any, error) {
	return c.Post(ctx, "/subscriptions/"+id+"/resume", map[string]any{"effective_from": effectiveFrom})
}

// ActivateSubscription activates a trialing subscription now.
func (c *Client) ActivateSubscription(ctx context.Context, id string) (map[string]any, error) {
	return c.Post(ctx, "/subscriptions/"+id+"/activate", map[string]any{})
}

// ChargeSubscription is a one-time charge: items like [{"price_id": "pri_..", "quantity": 1}].
func (c *Client) ChargeSubscription(ctx context.Context, id string, items []map[string]any, effectiveFrom string) (map[string]any, error) {
	return c.Post(ctx, "/subscriptions/"+id+"/charge", map[string]any{"items": items, "effective_from": effectiveFrom})
}

func (c *Client) UpdatePaymentMethodTransaction(ctx context.Context, subscriptionID string) (map[string]any, error) {
	return c.Get(ctx, "/subscriptions/"+subscriptionID+"/update-payment-method-transaction", nil)
}

// TransactionInvoice returns the invoice PDF URL of a transaction.
func (c *Client) TransactionInvoice(ctx context.Context, id string) (map[string]any, error) {
	return c.Get(ctx, "/transactions/"+id+"/invoice", nil)
}

func (c *Client) CreditNote(ctx context.Context, adjustmentID string) (map[string]any, error) {
	return c.Get(ctx, "/adjustments/"+adjustmentID+"/credit-note", nil)
}

func (c *Client) EventTypes(ctx context.Context) (map[string]any, error) {
	return c.Get(ctx, "/event-types", nil)
}

func (c *Client) ReplayNotification(ctx context.Context, id string) (map[string]any, error) {
	return c.Post(ctx, "/notifications/"+id+"/replay", map[string]any{})
}

func (c *Client) NotificationLogs(ctx context.Context, id string, params url.Values) (map[string]any, error) {
	return c.Get(ctx, "/notifications/"+id+"/logs", params)
}

// VerifyWebhook checks a Paddle-Signature header (ts=..;h1=..) against the raw body:
// HMAC-SHA256 of "ts:body" with the webhook secret, compared in constant time, and ts within
// maxAge of the app clock (0 = no age check).
func (c *Client) VerifyWebhook(ctx context.Context, payload []byte, signature string, maxAge time.Duration) (bool, error) {
	if c.config.WebhookSecret == "" {
		return false, ErrMissingWebhookSecret
	}
	parts := map[string]string{}
	for pair := range strings.SplitSeq(signature, ";") {
		if key, value, ok := strings.Cut(pair, "="); ok {
			if _, seen := parts[strings.TrimSpace(key)]; !seen {
				parts[strings.TrimSpace(key)] = strings.TrimSpace(value)
			}
		}
	}
	ts, err := strconv.ParseInt(parts["ts"], 10, 64)
	expected, hexErr := hex.DecodeString(parts["h1"])
	if err != nil || hexErr != nil || parts["h1"] == "" {
		return false, nil
	}
	if age := date.Now(ctx).Sub(time.Unix(ts, 0)).Abs(); maxAge > 0 && age > maxAge {
		return false, nil
	}
	mac := hmac.New(sha256.New, []byte(c.config.WebhookSecret))
	mac.Write([]byte(parts["ts"] + ":"))
	mac.Write(payload)
	return hmac.Equal(mac.Sum(nil), expected), nil
}

// Resource is one collection (/products, /subscriptions, ...).
type Resource struct {
	client *Client
	path   string
}

// List lists the collection; per_page is the configured default unless params sets it.
func (r Resource) List(ctx context.Context, params url.Values) (map[string]any, error) {
	query := url.Values{}
	for k, v := range params {
		query[k] = v
	}
	if !query.Has("per_page") {
		query.Set("per_page", strconv.Itoa(r.client.config.DefaultPerPage))
	}
	return r.client.Get(ctx, r.path, query)
}

func (r Resource) Get(ctx context.Context, id string) (map[string]any, error) {
	return r.client.Get(ctx, r.path+"/"+id, nil)
}

const adjustmentFields = `"transaction_id", "action", "reason" and "items" are all required.`

// required are the attributes Paddle requires per collection, with their error.
var required = map[string][][2]string{
	"/products": {
		{"name", `The "name" attribute is required.`},
		{"tax_category", `The "tax_category" attribute is required (e.g. standard, digital-goods, saas).`},
	},
	"/prices": {
		{"product_id", `Both "product_id" and "unit_price" are required.`},
		{"unit_price", `Both "product_id" and "unit_price" are required.`},
	},
	"/customers":    {{"email", `The "email" attribute is required.`}},
	"/transactions": {{"items", `The "items" array must not be empty.`}},
	"/discounts": {
		{"amount", `Both "amount" and "type" are required.`},
		{"type", `Both "amount" and "type" are required.`},
	},
	"/adjustments": {
		{"transaction_id", adjustmentFields}, {"action", adjustmentFields},
		{"reason", adjustmentFields}, {"items", adjustmentFields},
	},
}

func missing(value any) bool {
	if value == nil || value == "" {
		return true
	}
	v := reflect.ValueOf(value)
	return v.Kind() == reflect.Slice && v.Len() == 0
}

// Create checks the attributes Paddle requires (products name + tax_category, prices product_id +
// unit_price, customers email, transactions items, discounts amount + type, adjustments
// transaction_id + action + reason + items) and creates the entity.
func (r Resource) Create(ctx context.Context, attributes map[string]any) (map[string]any, error) {
	for _, field := range required[r.path] {
		if missing(attributes[field[0]]) {
			return nil, argumentError(field[1])
		}
	}
	if attributes == nil {
		attributes = map[string]any{}
	}
	return r.client.Post(ctx, r.path, attributes)
}

func (r Resource) Update(ctx context.Context, id string, attributes map[string]any) (map[string]any, error) {
	return r.client.Patch(ctx, r.path+"/"+id, attributes)
}

func (r Resource) Archive(ctx context.Context, id string) (map[string]any, error) {
	return r.Update(ctx, id, map[string]any{"status": "archived"})
}
