package nuvion

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

const testKey = "nv_live_sk_TESTKEY123"

var ctx = context.Background()

type answer struct {
	status int
	body   string
	err    error
}

// fake answers from a list (the last answer repeats) and records what it was sent.
type fake struct {
	answers []answer
	calls   []*http.Request
	bodies  []string
}

func (f *fake) RoundTrip(r *http.Request) (*http.Response, error) {
	f.calls = append(f.calls, r)
	body := ""
	if r.Body != nil {
		b, _ := io.ReadAll(r.Body)
		body = string(b)
	}
	f.bodies = append(f.bodies, body)
	a := f.answers[0]
	if len(f.answers) > 1 {
		f.answers = f.answers[1:]
	}
	if a.err != nil {
		return nil, a.err
	}
	return &http.Response{
		StatusCode: max(a.status, 200),
		Header:     http.Header{"X-Request-Id": {"req_1"}, "Location": {"https://elsewhere.invalid/"}},
		Body:       io.NopCloser(strings.NewReader(a.body)),
	}, nil
}

func ok(data string) answer { return answer{body: `{"status":"success","data":` + data + `}`} }

func fail(status int, kind string) answer {
	return answer{status: status, body: `{"status":"error","type":"` + kind + `","message":"no"}`}
}

func client(t *testing.T, answers ...answer) (*Client, *fake) {
	t.Helper()
	f := &fake{answers: answers}
	c, err := New(Config{APIKey: testKey, Environment: Sandbox, RetryDelay: time.Nanosecond, HTTPClient: &http.Client{Transport: f}})
	if err != nil {
		t.Fatal(err)
	}
	return c, f
}

func TestNewRefusesBadOptions(t *testing.T) {
	for _, c := range []Config{
		{Environment: Sandbox},
		{APIKey: "nv_live_pk_abc", Environment: Sandbox},
		{APIKey: testKey + "\n", Environment: Sandbox},
		{APIKey: testKey},
		{APIKey: testKey, Environment: "staging"},
	} {
		if _, err := New(c); err == nil {
			t.Errorf("accepted %q %q", c.APIKey, c.Environment)
		}
	}
}

func TestTheKeyIsNotPrinted(t *testing.T) {
	c, _ := client(t, ok(`{}`))
	for _, s := range []string{fmt.Sprint(c), fmt.Sprintf("%+v", c), fmt.Sprintf("%#v", c), fmt.Sprintf("%#v", c.Accounts)} {
		if strings.Contains(s, "TESTKEY") {
			t.Errorf("the key shows in %s", s)
		}
	}
}

func TestRequestShape(t *testing.T) {
	c, f := client(t, ok(`{"id":"t1","amount":100}`))
	got, err := c.Transfers.Get(ctx, "a/../b c", Params{"entity_id": "e1", "skip": nil})
	if err != nil || got.ID != "t1" || got.Amount != 100 {
		t.Fatal(got, err)
	}
	r := f.calls[0]
	if r.URL.String() != "https://api.nuvion.dev/transfers/a%2F..%2Fb%20c?entity_id=e1" {
		t.Error(r.URL)
	}
	if r.Header.Get("Authorization") != "Bearer "+testKey || r.Header.Get("X-API-Version") != "" {
		t.Error(r.Header)
	}
	for _, bad := range []string{"", ".", ".."} {
		if _, err := c.Transfers.Get(ctx, bad, nil); err == nil {
			t.Errorf("accepted the id %q", bad)
		}
	}
}

func TestReadsAreRetriedAndWritesAreNot(t *testing.T) {
	c, f := client(t, fail(503, "x"), answer{err: errors.New("reset")}, ok(`{"id":"a"}`))
	if _, err := c.Counterparties.Get(ctx, "a", nil); err != nil || len(f.calls) != 3 {
		t.Fatal(err, len(f.calls))
	}
	for _, a := range []answer{fail(500, "x"), {err: errors.New("reset")}} {
		c, f = client(t, a)
		_, err := c.Counterparties.Create(ctx, &CounterpartyParams{Type: "individual"})
		if err == nil || len(f.calls) != 1 {
			t.Fatal("a write was sent", len(f.calls), "times")
		}
	}
}

func TestARedirectIsNotFollowed(t *testing.T) {
	c, f := client(t, answer{status: 307})
	_, err := c.FXQuotes.Create(ctx, &FXQuoteParams{})
	var api *APIError
	if !errors.As(err, &api) || api.Status != 307 || len(f.calls) != 1 {
		t.Fatal(err, len(f.calls))
	}
}

func TestAPIErrorNamesTheFields(t *testing.T) {
	c, _ := client(t, answer{status: 422, body: `{"type":"error_validation","message":"Invalid.","validations":[{"to_currency":{"message":"is required"}}]}`})
	_, err := c.FXQuotes.Create(ctx, &FXQuoteParams{})
	var api *APIError
	if !errors.As(err, &api) || api.Type != "error_validation" || api.RequestID != "req_1" || api.Message != "Invalid. (to_currency: is required)" {
		t.Fatal(err)
	}
}

func TestASuccessThatIsNotJSONIsAnError(t *testing.T) {
	c, _ := client(t, answer{body: "<html>"})
	if _, err := c.Accounts.List(ctx, nil); err == nil {
		t.Fatal("accepted HTML")
	}
}

func TestAmountsMustBeIntegers(t *testing.T) {
	c, f := client(t, ok(`{}`))
	for _, body := range []Params{{"amount": 1.5}, {"amount": "100"}, {"a": []any{Params{"amount_from": 0.1}}}, {"amount": int64(1) << 60}} {
		if err := c.Request(ctx, "POST", "/x", nil, body, nil); err == nil {
			t.Errorf("accepted %v", body)
		}
	}
	if len(f.calls) != 0 {
		t.Fatal("a bad amount was sent")
	}
	if err := c.Request(ctx, "POST", "/x", nil, Params{"amount": 100.0, "note": 1.5}, nil); err != nil {
		t.Fatal(err)
	}
}

func TestAllFollowsCursorsAndStopsWithoutHasNext(t *testing.T) {
	c, f := client(t,
		ok(`{"data":[{"id":"1"}],"meta":{"pagination":{"has_next":true,"next_cursor":"c2"}}}`),
		ok(`{"data":[{"id":"2"}],"meta":{"pagination":{"has_next":false,"next_cursor":"c3"}}}`))
	var ids []string
	for a, err := range c.Accounts.All(ctx, Params{"limit": 1}) {
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, a.ID)
	}
	if strings.Join(ids, ",") != "1,2" || len(f.calls) != 2 || f.calls[1].URL.RawQuery != "cursor=c2&limit=1" {
		t.Fatal(ids, len(f.calls))
	}

	c, _ = client(t, ok(`{"cards":[{"id":"c"}],"pagination":{"has_next":false}}`))
	n := 0
	for range c.Cards.All(ctx, nil) {
		n++
	}
	if n != 1 {
		t.Fatal(n)
	}

	c, _ = client(t, fail(401, "x"))
	var seen []error
	for _, err := range c.Accounts.All(ctx, nil) {
		seen = append(seen, err)
	}
	if len(seen) != 1 || seen[0] == nil {
		t.Fatal(seen)
	}
}

func params() *TransferParams {
	return &TransferParams{AccountID: "a", Amount: 100, Currency: "GBP", PaymentType: "bank-transfer", UniqueReference: "r1"}
}

const existing = `{"id":"t1","account_id":"a","amount":100,"currency":"GBP","payment_type":"bank-transfer","unique_reference":"r1","type":"outflow"}`

func TestSend(t *testing.T) {
	lost := answer{err: errors.New("reset")}
	list := func(records string) answer { return ok(`{"data":[` + records + `]}`) }

	t.Run("resends with the same reference, then returns the existing transfer", func(t *testing.T) {
		c, f := client(t, lost, fail(409, "error_duplicate_resource"), list(existing))
		got, err := c.Transfers.Send(ctx, params())
		if err != nil || got.ID != "t1" || len(f.calls) != 3 || f.bodies[0] != f.bodies[1] {
			t.Fatal(got, err, len(f.calls))
		}
	})
	t.Run("another amount under the reference is a conflict", func(t *testing.T) {
		c, _ := client(t, fail(409, "d"), list(strings.Replace(existing, `"amount":100`, `"amount":900`, 1)))
		_, err := c.Transfers.Send(ctx, params())
		var conflict *TransferReferenceConflictError
		if !errors.As(err, &conflict) || conflict.Transfer.Amount != 900 {
			t.Fatal(err)
		}
	})
	t.Run("no answer and nothing found is an unknown outcome", func(t *testing.T) {
		c, f := client(t, lost, lost, lost, list(""))
		_, err := c.Transfers.Send(ctx, params())
		var unknown *TransferOutcomeUnknownError
		if !errors.As(err, &unknown) || unknown.UniqueReference != "r1" || len(f.calls) != 4 {
			t.Fatal(err, len(f.calls))
		}
	})
	t.Run("a refusal is returned as it came", func(t *testing.T) {
		c, f := client(t, fail(422, "bad"))
		_, err := c.Transfers.Send(ctx, params())
		var api *APIError
		if !errors.As(err, &api) || api.Status != 422 || len(f.calls) != 1 {
			t.Fatal(err)
		}
	})
	t.Run("needs a reference", func(t *testing.T) {
		c, f := client(t, ok(`{}`))
		if _, err := c.Transfers.Send(ctx, &TransferParams{}); err == nil || len(f.calls) != 0 {
			t.Fatal(err)
		}
	})
}

// Real sandbox deliveries, saved byte for byte to a webhook that was then deleted (see the note in the file).
func TestRealWebhookDeliveries(t *testing.T) {
	raw, err := os.ReadFile("testdata/webhooks.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixtures struct {
		Secret     string
		Deliveries []struct{ Event, Timestamp, Signature, Body string }
	}
	if err := json.Unmarshal(raw, &fixtures); err != nil || len(fixtures.Deliveries) == 0 {
		t.Fatal(err)
	}
	for _, d := range fixtures.Deliveries {
		h := http.Header{"x-nuvion-event-timestamp": {d.Timestamp}, "X-Nuvion-Event-Signature": {d.Signature}}
		at, parsed := parseTime(d.Timestamp)
		if !parsed {
			t.Fatal(d.Timestamp)
		}
		event, err := VerifyWebhook([]byte(d.Body), h, fixtures.Secret, VerifyOptions{Now: at.Add(time.Second)})
		if err != nil || event.Event != d.Event {
			t.Fatal(d.Event, err)
		}
		for name, check := range map[string]func() error{
			"changed body": func() error {
				_, err := VerifyWebhook([]byte(d.Body+" "), h, fixtures.Secret, VerifyOptions{Now: at})
				return err
			},
			"wrong secret": func() error {
				_, err := VerifyWebhook([]byte(d.Body), h, "nv_wsk_wrong", VerifyOptions{Now: at})
				return err
			},
			"old": func() error {
				_, err := VerifyWebhook([]byte(d.Body), h, fixtures.Secret, VerifyOptions{Now: at.Add(time.Hour)})
				return err
			},
		} {
			var bad *SignatureError
			if !errors.As(check(), &bad) {
				t.Error(d.Event, name, "was accepted")
			}
		}
	}
}

func TestRetrieveEventRecord(t *testing.T) {
	c, f := client(t, ok(`{"account":{"id":"a1"}}`))
	got, err := c.RetrieveEventRecord(ctx, &Event{Event: "accounts.created", Data: map[string]any{"account": map[string]any{"id": "a1", "entity_id": "e1"}}})
	if err != nil || got.(*AccountResult).Account.ID != "a1" || f.calls[0].URL.RequestURI() != "/accounts/a1?entity_id=e1" {
		t.Fatal(got, err)
	}
	if _, err := c.RetrieveEventRecord(ctx, &Event{Event: "inflows.completed", Data: map[string]any{"webhook_id": "w"}}); err == nil {
		t.Fatal("a test event has no record")
	}
}
