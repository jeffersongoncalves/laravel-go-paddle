![Laravel Go Paddle](banners/laravel-go-paddle.png)

# Laravel Go Paddle

[![Release](https://img.shields.io/github/v/release/jeffersongoncalves/laravel-go-paddle?style=flat-square)](https://github.com/jeffersongoncalves/laravel-go-paddle/releases)
[![Tests](https://img.shields.io/github/actions/workflow/status/jeffersongoncalves/laravel-go-paddle/tests.yml?branch=main&label=tests&style=flat-square)](https://github.com/jeffersongoncalves/laravel-go-paddle/actions/workflows/tests.yml)
[![License](https://img.shields.io/github/license/jeffersongoncalves/laravel-go-paddle?style=flat-square)](LICENSE.md)

[Paddle Billing](https://developer.paddle.com/api-reference/overview) API client for [Laravel for Go](https://go.laravel.com): products, prices, customers, subscriptions, transactions, discounts, adjustments, events, notifications, and webhook signature verification.

Go port of [jeffersongoncalves/laravel-paddle](https://github.com/jeffersongoncalves/laravel-paddle).

> Laravel for Go is in beta (0.x). This module follows it and may break with it until 1.0.

## Installation

```bash
go get github.com/jeffersongoncalves/laravel-go-paddle
```

```go
import paddle "github.com/jeffersongoncalves/laravel-go-paddle"

laravel.Options{
	Packages: []laravel.Package{paddle.New()},
}
```

| Env | Default | |
|---|---|---|
| `PADDLE_API_KEY` | | API key, sent as a bearer token |
| `PADDLE_SANDBOX` | `false` | `true` uses `https://sandbox-api.paddle.com` |
| `PADDLE_BASE_URL` | `https://api.paddle.com` | Overrides the sandbox switch |
| `PADDLE_WEBHOOK_SECRET` | | Notification destination secret |
| `PADDLE_DEFAULT_PER_PAGE` | `50` | |

## Usage

```go
p := paddle.From(ctx)

p.Products().Create(ctx, map[string]any{"name": "Pro", "tax_category": "saas"})
p.CreatePrice(ctx, "pro_1", "1000", "USD", "Monthly") // amount in the lowest unit
p.Subscriptions().List(ctx, url.Values{"status": {"active"}})
p.Customers().Get(ctx, "ctm_1")
p.Customers().Update(ctx, "ctm_1", map[string]any{"name": "Ada"})
p.Discounts().Archive(ctx, "dsc_1")

p.CancelSubscription(ctx, "sub_1", "next_billing_period")
p.PauseSubscription(ctx, "sub_1", "") // resumeAt optional
p.ChargeSubscription(ctx, "sub_1", []map[string]any{{"price_id": "pri_1", "quantity": 1}}, "immediately")
p.TransactionInvoice(ctx, "txn_1")
p.ReplayNotification(ctx, "ntf_1")

// in a webhook handler, with the raw body
ok, err := p.VerifyWebhook(ctx, body, r.Header.Get("Paddle-Signature"), 5*time.Second)
```

Collections: `Products`, `Prices`, `Customers`, `Subscriptions`, `Transactions`, `Discounts`, `Adjustments`, `Events`, `Notifications`, each with `List`, `Get`, `Create`, `Update` and `Archive`. Errors come back as `error`: `ErrInvalidArgument` for a missing required attribute or `ErrMissingWebhookSecret` (nothing sent), `*APIError` with Paddle's detail, code, status and body, or the HTTP error. `paddle.WithConfig(cfg)` builds a client without the env.

## Testing

```bash
go test ./...
```

## License

The MIT License (MIT). See [LICENSE](LICENSE.md).
