package paddle_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"

	"github.com/jeffersongoncalves/laravel-go-paddle"
)

func client() *paddle.Client {
	cfg := paddle.DefaultConfig()
	cfg.APIKey, cfg.WebhookSecret = "pdl_key", "whsec"
	return paddle.WithConfig(cfg)
}

func sign(ts int64, body string) string {
	mac := hmac.New(sha256.New, []byte("whsec"))
	fmt.Fprintf(mac, "%d:%s", ts, body)
	return fmt.Sprintf("ts=%d;h1=%s", ts, hex.EncodeToString(mac.Sum(nil)))
}

func TestCallsTheAPI(t *testing.T) {
	app := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{paddle.New()}})
	http := httpclienttest.New(app).Respond("*", httpclienttest.JSON(map[string]any{"data": map[string]any{"id": "pro_1"}}))
	ctx := app.Context()
	p := client()

	product, err := p.Products().Create(ctx, map[string]any{"name": "Pro", "tax_category": "saas"})
	if err != nil || product["data"].(map[string]any)["id"] != "pro_1" {
		t.Fatalf("product = %v, %v", product, err)
	}
	if _, err := p.CreatePrice(ctx, "pro_1", "1000", "USD", "Monthly"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Subscriptions().List(ctx, url.Values{"status": {"active"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.CancelSubscription(ctx, "sub_1", "immediately"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Customers().Archive(ctx, "ctm_1"); err != nil {
		t.Fatal(err)
	}

	sent := http.Sent()
	if sent[0].URL != "https://api.paddle.com/products" || !sent[0].HasHeader("Authorization", "Bearer pdl_key") {
		t.Errorf("sent[0] = %s %v", sent[0].URL, sent[0].Header)
	}
	price, _ := sent[1].JSON[map[string]any]()
	if !reflect.DeepEqual(price["unit_price"], map[string]any{"amount": "1000", "currency_code": "USD"}) {
		t.Errorf("price = %v", price)
	}
	if sent[2].URL != "https://api.paddle.com/subscriptions?per_page=50&status=active" {
		t.Errorf("sent[2] = %s", sent[2].URL)
	}
	cancel, _ := sent[3].JSON[map[string]any]()
	if !reflect.DeepEqual(cancel, map[string]any{"effective_from": "immediately"}) {
		t.Errorf("cancel = %v", cancel)
	}
	if sent[4].Method != "PATCH" || sent[4].URL != "https://api.paddle.com/customers/ctm_1" {
		t.Errorf("sent[4] = %s %s", sent[4].Method, sent[4].URL)
	}
}

func TestErrors(t *testing.T) {
	app := laraveltest.New(t, laravel.Options{})
	httpclienttest.New(app).Respond("*", httpclienttest.JSON(map[string]any{
		"error": map[string]any{"type": "request_error", "code": "not_found", "detail": "Entity pro_x not found"}}).WithStatus(404))
	ctx := app.Context()
	p := client()

	if _, err := p.Products().Create(ctx, map[string]any{"name": "Pro"}); !errors.Is(err, paddle.ErrInvalidArgument) {
		t.Errorf("err = %v", err)
	}
	if _, err := p.Transactions().Create(ctx, map[string]any{"items": []any{}}); !errors.Is(err, paddle.ErrInvalidArgument) {
		t.Errorf("err = %v", err)
	}
	_, err := p.Products().Get(ctx, "pro_x")
	var api *paddle.APIError
	if !errors.As(err, &api) || api.Status != 404 || api.Code != "not_found" || api.Message != "Entity pro_x not found" {
		t.Errorf("err = %v", err)
	}
}

func TestVerifiesWebhookSignatures(t *testing.T) {
	ctx := laraveltest.New(t, laravel.Options{}).Context()
	p := client()
	body := `{"event_type":"subscription.created"}`
	now := date.Now(ctx).Unix()
	check := func(payload, signature string, maxAge time.Duration, want bool) {
		t.Helper()
		if ok, err := p.VerifyWebhook(ctx, []byte(payload), signature, maxAge); err != nil || ok != want {
			t.Errorf("VerifyWebhook(%q, %q, %v) = %v, %v", payload, signature, maxAge, ok, err)
		}
	}
	check(body, sign(now, body), 5*time.Second, true)
	check("tampered", sign(now, body), 5*time.Second, false)
	check(body, sign(now-60, body), 5*time.Second, false)
	check(body, sign(now-60, body), 0, true)
	check(body, "h1=abc", 5*time.Second, false)
	if _, err := paddle.WithConfig(paddle.DefaultConfig()).VerifyWebhook(ctx, nil, "", 5*time.Second); !errors.Is(err, paddle.ErrMissingWebhookSecret) {
		t.Errorf("err = %v", err)
	}
}
