// Command smoke runs the SDK against the Nuvion sandbox.
//
//	NUVION_API_KEY=<sandbox secret key> go run ./internal/smoke
//
// It sends small sandbox transfers (1.00 GBP by bank and twice by book, 100.00 KES by mobile money, 2.00 USDC), opens
// a funding session, creates one account, counterparties and payment details, and registers a webhook that it deletes
// at the end. The key is read from the environment and never printed.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"net/http"
	"os"
	"time"

	nuvion "github.com/umohpyro/nuvion-go"
)

var (
	ctx            = context.Background()
	passed, failed int
)

func step(name string, fn func() (string, error)) {
	detail, err := fn()
	if err != nil {
		failed++
		var api *nuvion.APIError
		if errors.As(err, &api) {
			err = fmt.Errorf("%w [request %s]", err, api.RequestID)
		}
		fmt.Printf("FAIL  %s: %v\n", name, err)
		return
	}
	passed++
	fmt.Printf("ok    %s  (%s)\n", name, detail)
}

func expect(cond bool, what string) error {
	if !cond {
		return errors.New("expected " + what)
	}
	return nil
}

// status passes when err is the API error with that HTTP status.
func status(err error, want int) (string, error) {
	var api *nuvion.APIError
	if errors.As(err, &api) && api.Status == want {
		return fmt.Sprintf("%d %s", api.Status, api.Type), nil
	}
	return "", fmt.Errorf("expected HTTP %d, got %v", want, err)
}

func first[T any](seq iter.Seq2[T, error], n int) ([]T, error) {
	var out []T
	for v, err := range seq {
		if err != nil {
			return out, err
		}
		if out = append(out, v); len(out) == n {
			break
		}
	}
	return out, nil
}

func ref(what string) string {
	return fmt.Sprintf("nuvion-go-smoke-%s-%d", what, time.Now().UnixNano())
}

// dropFirstPost lets the first POST reach Nuvion, then throws its answer away, as a dropped connection would.
type dropFirstPost struct{ posts int }

func (d *dropFirstPost) RoundTrip(r *http.Request) (*http.Response, error) {
	res, err := http.DefaultTransport.RoundTrip(r)
	if err == nil && r.Method == http.MethodPost {
		if d.posts++; d.posts == 1 {
			res.Body.Close()
			return nil, errors.New("the answer was thrown away by the smoke test")
		}
	}
	return res, err
}

func address(country, city, line, state, postal string) map[string]any {
	return map[string]any{"line1": line, "city": city, "state_or_province": state, "postal_code": postal, "country": country}
}

func person(first, last string, addr map[string]any) *nuvion.CounterpartyParams {
	return &nuvion.CounterpartyParams{Type: "individual", Nickname: first + " " + last + " (nuvion-go smoke)",
		Profile: map[string]any{"first_name": first, "last_name": last, "relationship": "vendor", "email": first + "@example.com", "address": addr}}
}

func main() {
	key := os.Getenv("NUVION_API_KEY")
	n, err := nuvion.New(nuvion.Config{APIKey: key, Environment: nuvion.Sandbox})
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}

	hook := &nuvion.Webhook{}
	step("webhooks.create", func() (string, error) {
		w, err := n.Webhooks.Create(ctx, &nuvion.WebhookParams{URL: "https://nuvion-go-smoke.invalid/hook",
			Description: "nuvion-go smoke (deleted at the end)", ExpiresIn: 2592000, EnabledEvents: map[string]any{"all": true}})
		if err != nil {
			return "", err
		}
		hook = w
		return w.ID, expect(w.ID != "" && len(w.Secret) > 7, "an id and a secret")
	})

	var accounts []nuvion.Account
	step("accounts.All (every page)", func() (string, error) {
		accounts, err = first(n.Accounts.All(ctx, nuvion.Params{"limit": 50}), -1)
		return fmt.Sprintf("%d accounts", len(accounts)), err
	})
	richest := func(currency, not string) nuvion.Account {
		var best nuvion.Account
		for _, a := range accounts {
			if a.Currency == currency && a.ID != not && a.NuvionBAN != "" && (best.ID == "" || a.Balance.Available > best.Balance.Available) {
				best = a
			}
		}
		return best
	}
	gbp := richest("GBP", "")
	root := gbp.EntityID

	step("entities.Get, List, All", func() (string, error) {
		e, err := n.Entities.Get(ctx, root)
		if err != nil {
			return "", err
		}
		all, err := first(n.Entities.All(ctx, nuvion.Params{"limit": 1}), 2)
		if err != nil {
			return "", err
		}
		return e.Entity.Status, expect(e.Entity.ID == root && len(all) == 2, "the entity and two in All")
	})

	created := &nuvion.AccountResult{}
	step("accounts.Create, Get, Update", func() (string, error) {
		c, err := n.Accounts.Create(ctx, &nuvion.AccountParams{Type: "checking", Currency: "GBP", DisplayName: ref("account")})
		if err != nil {
			return "", err
		}
		created = c
		if _, err := n.Accounts.Update(ctx, c.Account.ID, &nuvion.AccountParams{DisplayName: "nuvion-go smoke renamed"}); err != nil {
			return "", err
		}
		got, err := n.Accounts.Get(ctx, c.Account.ID, nil)
		if err != nil {
			return "", err
		}
		return c.Account.ID, expect(got.Account.DisplayName == "nuvion-go smoke renamed", "the new name")
	})
	step("accounts.List and Statements", func() (string, error) {
		p, err := n.Accounts.List(ctx, nuvion.Params{"limit": 2})
		if err != nil {
			return "", err
		}
		now := time.Now().UTC()
		s, err := n.Accounts.Statements(ctx, gbp.ID, nuvion.Params{"year": now.Year(), "month": int(now.Month()), "limit": 5})
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%d transactions", len(s.Transactions)), expect(len(p.Data) == 2 && s.AccountID == gbp.ID, "a page and a statement")
	})
	step("accountDetails.Create, Get, List", func() (string, error) {
		d, err := n.AccountDetails.Create(ctx, &nuvion.AccountDetailsParams{AccountID: created.Account.ID})
		if err != nil {
			return "", err
		}
		p, err := n.AccountDetails.List(ctx, nuvion.Params{"limit": 5})
		if err != nil {
			return "", err
		}
		if len(p.Data) == 0 {
			return "", errors.New("expected account details")
		}
		got, err := n.AccountDetails.Get(ctx, p.Data[0].ID, nil)
		if err != nil {
			return "", err
		}
		return d.AccountDetails.Status, expect(d.AccountDetails.AccountID == created.Account.ID && got.AccountDetail.ID == p.Data[0].ID, "the records")
	})
	step("bankCodes.Get", func() (string, error) {
		banks, err := n.BankCodes.Get(ctx, "NG")
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%d banks", len(banks)), expect(len(banks) > 0 && banks[0].BankName != "", "banks")
	})
	step("fxQuotes.Create and Get", func() (string, error) {
		q, err := n.FXQuotes.Create(ctx, &nuvion.FXQuoteParams{FromCurrency: "GBP", ToCurrency: "EUR", AmountFrom: 1000, AccountID: gbp.ID})
		if err != nil {
			return "", err
		}
		got, err := n.FXQuotes.Get(ctx, q.ID, nil)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("rate %v", q.Rate), expect(got.ID == q.ID && q.AmountTo > 0 && q.Quote.ExpiresAt > 0, "the quote")
	})

	var sent []*nuvion.Transfer
	pay := func(label string, from nuvion.Account, party *nuvion.CounterpartyParams, detail nuvion.PaymentDetailParams, kind string, amount int64) *nuvion.TransferParams {
		var p *nuvion.TransferParams
		step("counterparty, payment detail and transfer ("+label+")", func() (string, error) {
			c, err := n.Counterparties.Create(ctx, party)
			if err != nil {
				return "", err
			}
			detail.CounterpartyID = c.ID
			d, err := n.PaymentDetails.Create(ctx, &detail)
			if err != nil {
				return "", err
			}
			p = &nuvion.TransferParams{AccountID: from.ID, CounterpartyID: c.ID, PaymentDetailID: d.ID, Amount: amount,
				Currency: detail.Currency, PaymentType: kind, Narration: "nuvion-go smoke " + label, UniqueReference: ref(label)}
			t, err := n.Transfers.Create(ctx, p)
			if err != nil {
				return "", err
			}
			sent = append(sent, t)
			return t.ID + " " + t.Status, expect(t.ID != "" && t.Amount == amount, "a transfer")
		})
		return p
	}
	gb := address("GB", "London", "1 Canada Square", "London", "E14 5AB")
	bank := pay("bank", gbp, person("Jane", "Smith", gb), nuvion.PaymentDetailParams{PaymentMethod: "bank-transfer", Currency: "GBP",
		AccountHolderName: "Jane Smith", Country: "GB", SortCode: "200000", AccountNumber: "55779911", BankName: "Barclays"}, "bank-transfer", 100)
	pay("mobile money", richest("KES", ""), person("Amani", "Joseph", address("KE", "Nairobi", "Kenyatta Avenue", "Nairobi", "00100")),
		nuvion.PaymentDetailParams{PaymentMethod: "momo-transfer", Currency: "KES", AccountHolderName: "Amani Joseph", Country: "KE",
			Scheme: "mpesa", PhoneNumber: "+254712345678"}, "momo-transfer", 10000)
	pay("stablecoin", richest("USC", ""), person("Alex", "Johnson", address("US", "New York", "1 Main Street", "NY", "10001")),
		nuvion.PaymentDetailParams{PaymentMethod: "stablecoin-transfer", Currency: "USC", AccountHolderName: "Alex Johnson",
			BlockchainNetwork: "ETH_MAINNET", WalletAddress: "0x1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a0b"}, "stablecoin-transfer", 200)
	book := pay("book", gbp, &nuvion.CounterpartyParams{Type: "business", Nickname: "nuvion-go smoke account",
		Profile: map[string]any{"legal_name": "nuvion-go smoke", "relationship": "supplier", "email": "smoke@example.com", "registered_address": gb}},
		nuvion.PaymentDetailParams{PaymentMethod: "book-transfer", Currency: "GBP", AccountHolderName: "nuvion-go smoke",
			AccountNumber: richest("GBP", gbp.ID).NuvionBAN}, "book-transfer", 100)

	step("counterparties.Get, Update, List, PaymentDetails; paymentDetails.Get, Update", func() (string, error) {
		id := bank.CounterpartyID
		if _, err := n.Counterparties.Update(ctx, id, &nuvion.CounterpartyParams{Nickname: "Jane (renamed)"}); err != nil {
			return "", err
		}
		c, err := n.Counterparties.Get(ctx, id, nil)
		if err != nil {
			return "", err
		}
		list, err := first(n.Counterparties.All(ctx, nuvion.Params{"limit": 1}), 2)
		if err != nil {
			return "", err
		}
		details, err := first(n.Counterparties.AllPaymentDetails(ctx, id, nil), -1)
		if err != nil {
			return "", err
		}
		if _, err := n.PaymentDetails.Update(ctx, bank.PaymentDetailID, &nuvion.PaymentDetailParams{AccountHolderName: "Jane A Smith"}); err != nil {
			return "", err
		}
		d, err := n.PaymentDetails.Get(ctx, bank.PaymentDetailID, nil)
		if err != nil {
			return "", err
		}
		return c.Nickname, expect(c.Nickname == "Jane (renamed)" && len(list) == 2 && len(details) == 1 && d.AccountHolderName == "Jane A Smith", "the changes")
	})

	step("transfers.Send with the first answer lost", func() (string, error) {
		drop := &dropFirstPost{}
		lossy, err := nuvion.New(nuvion.Config{APIKey: key, Environment: nuvion.Sandbox, HTTPClient: &http.Client{Transport: drop}})
		if err != nil {
			return "", err
		}
		p := *book
		p.UniqueReference = ref("send")
		t, err := lossy.Transfers.Send(ctx, &p)
		if err != nil {
			return "", err
		}
		page, err := n.Transfers.List(ctx, nuvion.Params{"unique_reference": p.UniqueReference})
		if err != nil {
			return "", err
		}
		if err := expect(drop.posts == 2 && len(page.Data) == 1 && page.Data[0].ID == t.ID, "one transfer after a resend"); err != nil {
			return "", err
		}
		p.Amount = 200
		_, err = n.Transfers.Send(ctx, &p)
		var conflict *nuvion.TransferReferenceConflictError
		return t.ID + " " + t.Status, expect(errors.As(err, &conflict), "a conflict for another amount")
	})
	step("transfers.Get and All", func() (string, error) {
		for _, t := range sent {
			if got, err := n.Transfers.Get(ctx, t.ID, nil); err != nil || got.ID != t.ID {
				return "", fmt.Errorf("transfer %s: %v", t.ID, err)
			}
		}
		two, err := first(n.Transfers.All(ctx, nuvion.Params{"limit": 1, "type": "outflow"}), 2)
		return fmt.Sprintf("%d read back", len(sent)), errors.Join(err, expect(len(two) == 2, "two pages"))
	})
	step("a reused reference is a 409", func() (string, error) {
		_, err := n.Transfers.Create(ctx, bank)
		return status(err, 409)
	})
	step("an unknown transfer is a 404", func() (string, error) {
		_, err := n.Transfers.Get(ctx, "01HXYZ0000ABCDEFGHJKMNPQRS", nil)
		return status(err, 404)
	})
	step("fundingSessions.Create, Get, List", func() (string, error) {
		s, err := n.FundingSessions.Create(ctx, &nuvion.FundingSessionParams{AccountID: gbp.ID, Amount: 10000, Currency: "GBP",
			CountryCode: "GB", FundingType: "open-banking", RedirectURL: "https://example.com/paid", UniqueReference: ref("session"), Narration: "nuvion-go smoke"})
		if err != nil {
			return "", err
		}
		got, err := n.FundingSessions.Get(ctx, s.ID, nil)
		if err != nil {
			return "", err
		}
		p, err := n.FundingSessions.List(ctx, nuvion.Params{"limit": 1})
		if err != nil {
			return "", err
		}
		return s.Status, expect(s.CheckoutURL != "" && got.ID == s.ID && len(p.Data) == 1, "the session")
	})
	step("rfis.List, cards.List, businessCategories.List", func() (string, error) {
		rfis, err := n.RFIs.List(ctx, nil)
		if err != nil {
			return "", err
		}
		cards, err := first(n.Cards.All(ctx, nil), -1)
		if err != nil {
			return "", err
		}
		_, err = n.BusinessCategories.List(ctx, nil)
		return fmt.Sprintf("%d rfis, %d cards", len(rfis.Data), len(cards)), err
	})
	step("webhooks.Get, Update, List, Test, Logs and verification", func() (string, error) {
		if _, err := n.Webhooks.Update(ctx, hook.ID, &nuvion.WebhookParams{Description: "nuvion-go smoke (updated)"}); err != nil {
			return "", err
		}
		got, err := n.Webhooks.Get(ctx, hook.ID, nil)
		if err != nil {
			return "", err
		}
		if _, err := n.Webhooks.List(ctx, nuvion.Params{"limit": 1}); err != nil {
			return "", err
		}
		if _, err := n.Webhooks.Test(ctx, nuvion.Params{"entity_webhook_id": hook.ID, "event_group": "inflows", "event_name": "completed"}); err != nil {
			return "", err
		}
		logs, err := first(n.Webhooks.AllLogs(ctx, nuvion.Params{"entity_webhook_id": hook.ID}), -1)
		if err != nil {
			return "", err
		}
		// The log holds the body as parsed JSON; for the test delivery, compact JSON gives the signed string again.
		verified := 0
		for _, l := range logs {
			body, _ := l.Request.Body.(map[string]any)
			data, _ := body["data"].(map[string]any)
			if data["webhook_id"] != hook.ID {
				continue
			}
			header := http.Header{}
			for k, v := range l.Request.Headers {
				header.Set(k, fmt.Sprint(v))
			}
			// Go sorts map keys, so try the signed order: event, then data.
			name, _ := json.Marshal(body["event"])
			inner, _ := json.Marshal(body["data"])
			raw := []byte(`{"event":` + string(name) + `,"data":` + string(inner) + `}`)
			if _, err := nuvion.VerifyWebhook(raw, header, hook.Secret, nuvion.VerifyOptions{Tolerance: -1}); err != nil {
				return "", err
			}
			verified++
		}
		return fmt.Sprintf("%d deliveries logged", len(logs)), expect(got.Description == "nuvion-go smoke (updated)" && verified > 0, "a verified test delivery")
	})
	step("webhooks.Delete", func() (string, error) {
		if _, err := n.Webhooks.Delete(ctx, hook.ID, nil); err != nil {
			return "", err
		}
		_, err := n.Webhooks.Get(ctx, hook.ID, nil)
		return status(err, 404)
	})
	step("accounts.Delete (the smoke account)", func() (string, error) {
		_, err := n.Accounts.Delete(ctx, created.Account.ID, nil)
		return "deleted", err
	})

	fmt.Printf("\n%d passed, %d failed\n", passed, failed)
	if failed > 0 {
		os.Exit(1)
	}
}
