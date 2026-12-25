package nuvion

// In the methods below, q holds query filters and may be nil. Pass "entity_id" in it (or EntityID on a params
// struct) to act for a direct child entity.

import (
	"context"
	"errors"
	"iter"
	"net/url"
)

// Record is an answer this SDK does not give a type of its own.
type Record = map[string]any

// id makes a value safe for a URL path: required, and encoded so it cannot change the path.
func id(value string) (string, error) {
	if value == "" || value == "." || value == ".." {
		return "", errors.New("nuvion: an id is required")
	}
	return url.PathEscape(value), nil
}

func call[T any](ctx context.Context, c *Client, method, path string, q Params, body any) (*T, error) {
	out := new(T)
	if err := c.Request(ctx, method, path, q, body, out); err != nil {
		return nil, err
	}
	return out, nil
}

// withID calls prefix/{id}suffix.
func withID[T any](ctx context.Context, c *Client, method, prefix, value, suffix string, q Params, body any) (*T, error) {
	v, err := id(value)
	if err != nil {
		return nil, err
	}
	return call[T](ctx, c, method, prefix+"/"+v+suffix, q, body)
}

// optional keeps an empty Params from being sent as a body.
func optional(p Params) any {
	if len(p) == 0 {
		return nil
	}
	return p
}

// page is every shape a list comes in: the card lists name their records `cards` and `payments`, with `pagination`
// beside them.
type page[T any] struct {
	Data     []T `json:"data"`
	Cards    []T `json:"cards"`
	Payments []T `json:"payments"`
	Meta     struct {
		Pagination *Pagination `json:"pagination"`
	} `json:"meta"`
	Pagination *Pagination `json:"pagination"`
}

// paginate walks a list page by page. It stops after yielding an error.
func paginate[T any](ctx context.Context, c *Client, path string, q Params) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		query := Params{}
		for k, v := range q {
			query[k] = v
		}
		for {
			var p page[T]
			if err := c.Request(ctx, "GET", path, query, nil, &p); err != nil {
				var zero T
				yield(zero, err)
				return
			}
			for _, records := range [][]T{p.Data, p.Cards, p.Payments} {
				for _, r := range records {
					if !yield(r, nil) {
						return
					}
				}
			}
			info := p.Meta.Pagination
			if info == nil {
				info = p.Pagination
			}
			// has_next is the signal; a cursor alone is not.
			if info == nil || !info.HasNext || info.NextCursor == "" {
				return
			}
			query["cursor"] = info.NextCursor
		}
	}
}

func failed[T any](err error) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		var zero T
		yield(zero, err)
	}
}

// Accounts and their balances.
type Accounts struct{ c *Client }

func (s *Accounts) Create(ctx context.Context, p *AccountParams) (*AccountResult, error) {
	return call[AccountResult](ctx, s.c, "POST", "/accounts", nil, p)
}

func (s *Accounts) Get(ctx context.Context, accountID string, q Params) (*AccountResult, error) {
	return withID[AccountResult](ctx, s.c, "GET", "/accounts", accountID, "", q, nil)
}

func (s *Accounts) List(ctx context.Context, q Params) (*Page[Account], error) {
	return call[Page[Account]](ctx, s.c, "GET", "/accounts", q, nil)
}

func (s *Accounts) All(ctx context.Context, q Params) iter.Seq2[Account, error] {
	return paginate[Account](ctx, s.c, "/accounts", q)
}

// Update changes an account. Nuvion answers with it as it was before: Get it to read the new values.
func (s *Accounts) Update(ctx context.Context, accountID string, p *AccountParams) (*Record, error) {
	return withID[Record](ctx, s.c, "PATCH", "/accounts", accountID, "", nil, p)
}

// Statements covers one month, or a range within one month. The next page's cursor is Pagination.NextCursor.
func (s *Accounts) Statements(ctx context.Context, accountID string, q Params) (*Statement, error) {
	return withID[Statement](ctx, s.c, "GET", "/accounts", accountID, "/statements", q, nil)
}

// Delete needs a zero balance (Nuvion answers 500 otherwise). Cards on the account stay active. entity_id goes in
// the body: Nuvion ignores it in the query on a DELETE.
func (s *Accounts) Delete(ctx context.Context, accountID string, body Params) (*Record, error) {
	return withID[Record](ctx, s.c, "DELETE", "/accounts", accountID, "", nil, optional(body))
}

// AccountDetailsService manages the bank coordinates (or wallet address) of accounts. Each account holds one set,
// bound for good once created.
type AccountDetailsService struct{ c *Client }

// Create answers with the details under "account_details"; they start pending and become active.
func (s *AccountDetailsService) Create(ctx context.Context, p *AccountDetailsParams) (*struct {
	AccountDetails AccountDetails `json:"account_details"`
}, error) {
	return call[struct {
		AccountDetails AccountDetails `json:"account_details"`
	}](ctx, s.c, "POST", "/account-details", nil, p)
}

func (s *AccountDetailsService) Get(ctx context.Context, detailsID string, q Params) (*struct {
	AccountDetail AccountDetails `json:"account_detail"`
}, error) {
	return withID[struct {
		AccountDetail AccountDetails `json:"account_detail"`
	}](ctx, s.c, "GET", "/account-details", detailsID, "", q, nil)
}

// List gives one page. This list sends no next cursor, so there is no All: use limit (up to 100) or account_id.
func (s *AccountDetailsService) List(ctx context.Context, q Params) (*Page[AccountDetails], error) {
	return call[Page[AccountDetails]](ctx, s.c, "GET", "/account-details", q, nil)
}

// Counterparties are the people and businesses an entity pays. Creating one is not deduplicated by Nuvion, so after
// a failure with no answer, check the list before creating another.
type Counterparties struct{ c *Client }

func (s *Counterparties) Create(ctx context.Context, p *CounterpartyParams) (*Counterparty, error) {
	return call[Counterparty](ctx, s.c, "POST", "/counterparties", nil, p)
}

func (s *Counterparties) Get(ctx context.Context, counterpartyID string, q Params) (*Counterparty, error) {
	return withID[Counterparty](ctx, s.c, "GET", "/counterparties", counterpartyID, "", q, nil)
}

func (s *Counterparties) List(ctx context.Context, q Params) (*Page[Counterparty], error) {
	return call[Page[Counterparty]](ctx, s.c, "GET", "/counterparties", q, nil)
}

func (s *Counterparties) All(ctx context.Context, q Params) iter.Seq2[Counterparty, error] {
	return paginate[Counterparty](ctx, s.c, "/counterparties", q)
}

func (s *Counterparties) Update(ctx context.Context, counterpartyID string, p *CounterpartyParams) (*Counterparty, error) {
	return withID[Counterparty](ctx, s.c, "PATCH", "/counterparties", counterpartyID, "", nil, p)
}

// Deactivate cannot be undone through the API. Nuvion still accepts transfers to an inactive counterparty, so check
// its Status before you pay it.
func (s *Counterparties) Deactivate(ctx context.Context, counterpartyID string, body Params) (*Record, error) {
	return withID[Record](ctx, s.c, "POST", "/counterparties", counterpartyID, "/deactivate", nil, optional(body))
}

// PaymentDetails lists a counterparty's payment details, oldest first.
func (s *Counterparties) PaymentDetails(ctx context.Context, counterpartyID string, q Params) (*Page[PaymentDetail], error) {
	return withID[Page[PaymentDetail]](ctx, s.c, "GET", "/counterparties", counterpartyID, "/payment-details", q, nil)
}

func (s *Counterparties) AllPaymentDetails(ctx context.Context, counterpartyID string, q Params) iter.Seq2[PaymentDetail, error] {
	v, err := id(counterpartyID)
	if err != nil {
		return failed[PaymentDetail](err)
	}
	return paginate[PaymentDetail](ctx, s.c, "/counterparties/"+v+"/payment-details", q)
}

// PaymentDetails are where a counterparty is paid.
type PaymentDetails struct{ c *Client }

func (s *PaymentDetails) Create(ctx context.Context, p *PaymentDetailParams) (*PaymentDetail, error) {
	return call[PaymentDetail](ctx, s.c, "POST", "/payment-details", nil, p)
}

func (s *PaymentDetails) Get(ctx context.Context, detailID string, q Params) (*PaymentDetail, error) {
	return withID[PaymentDetail](ctx, s.c, "GET", "/payment-details", detailID, "", q, nil)
}

func (s *PaymentDetails) Update(ctx context.Context, detailID string, p *PaymentDetailParams) (*PaymentDetail, error) {
	return withID[PaymentDetail](ctx, s.c, "PATCH", "/payment-details", detailID, "", nil, p)
}

// FXQuotes hold a rate for a short time, to pass to a transfer as FXQuoteID.
type FXQuotes struct{ c *Client }

func (s *FXQuotes) Create(ctx context.Context, p *FXQuoteParams) (*FXQuote, error) {
	return call[FXQuote](ctx, s.c, "POST", "/fx-quotes", nil, p)
}

func (s *FXQuotes) Get(ctx context.Context, quoteID string, q Params) (*FXQuote, error) {
	return withID[FXQuote](ctx, s.c, "GET", "/fx-quotes", quoteID, "", q, nil)
}

// FundingSessions collect money into an account. A create is never retried: if it fails with no answer, list the
// sessions before creating another.
type FundingSessions struct{ c *Client }

func (s *FundingSessions) Create(ctx context.Context, p *FundingSessionParams) (*FundingSession, error) {
	return call[FundingSession](ctx, s.c, "POST", "/funding-sessions", nil, p)
}

func (s *FundingSessions) Get(ctx context.Context, sessionID string, q Params) (*FundingSession, error) {
	return withID[FundingSession](ctx, s.c, "GET", "/funding-sessions", sessionID, "", q, nil)
}

func (s *FundingSessions) List(ctx context.Context, q Params) (*Page[FundingSession], error) {
	return call[Page[FundingSession]](ctx, s.c, "GET", "/funding-sessions", q, nil)
}

func (s *FundingSessions) All(ctx context.Context, q Params) iter.Seq2[FundingSession, error] {
	return paginate[FundingSession](ctx, s.c, "/funding-sessions", q)
}

// Update is Interac only: it asks Nuvion to check with the bank. Untested in the sandbox.
func (s *FundingSessions) Update(ctx context.Context, sessionID string, body Params) (*Record, error) {
	return withID[Record](ctx, s.c, "PATCH", "/funding-sessions", sessionID, "", nil, optional(body))
}

// Entities are the entity behind the key and the child entities it created.
type Entities struct{ c *Client }

func (s *Entities) Get(ctx context.Context, entityID string) (*EntityResult, error) {
	return withID[EntityResult](ctx, s.c, "GET", "/entities", entityID, "", nil, nil)
}

func (s *Entities) List(ctx context.Context, q Params) (*Page[Entity], error) {
	return call[Page[Entity]](ctx, s.c, "GET", "/entities", q, nil)
}

func (s *Entities) All(ctx context.Context, q Params) iter.Seq2[Entity, error] {
	return paginate[Entity](ctx, s.c, "/entities", q)
}

// CreateIndividual makes a child individual entity. See the Nuvion reference for the fields.
func (s *Entities) CreateIndividual(ctx context.Context, body Params) (*Record, error) {
	return call[Record](ctx, s.c, "POST", "/individual-entities", nil, body)
}

func (s *Entities) UpdateIndividual(ctx context.Context, entityID string, body Params) (*Record, error) {
	return withID[Record](ctx, s.c, "PATCH", "/individual-entities", entityID, "", nil, body)
}

// CreateBusiness makes a child business entity. See the Nuvion reference for the fields.
func (s *Entities) CreateBusiness(ctx context.Context, body Params) (*Record, error) {
	return call[Record](ctx, s.c, "POST", "/business-entities", nil, body)
}

func (s *Entities) UpdateBusiness(ctx context.Context, entityID string, body Params) (*Record, error) {
	return withID[Record](ctx, s.c, "PATCH", "/business-entities", entityID, "", nil, body)
}

// OnboardingProgress says what is still missing before an entity can be submitted for review.
func (s *Entities) OnboardingProgress(ctx context.Context, entityID string) (*Record, error) {
	if _, err := id(entityID); err != nil {
		return nil, err
	}
	return call[Record](ctx, s.c, "GET", "/onboarding-progress", Params{"entity_id": entityID}, nil)
}

// SubmitForReview sends an incomplete entity for KYC or KYB review.
func (s *Entities) SubmitForReview(ctx context.Context, entityID string) (*Record, error) {
	if _, err := id(entityID); err != nil {
		return nil, err
	}
	return call[Record](ctx, s.c, "POST", "/onboarding-submissions", nil, Params{"entity_id": entityID})
}

// BankCodes lists the banks of a country.
type BankCodes struct{ c *Client }

// Get takes an ISO 3166 alpha-2 code, such as "NG".
func (s *BankCodes) Get(ctx context.Context, country string) ([]BankCode, error) {
	out, err := withID[[]BankCode](ctx, s.c, "GET", "/bank-codes", country, "", nil, nil)
	if err != nil {
		return nil, err
	}
	return *out, nil
}

// RFIs are requests for information Nuvion needs before it can continue.
type RFIs struct{ c *Client }

func (s *RFIs) Get(ctx context.Context, rfiID string, q Params) (*RFI, error) {
	return withID[RFI](ctx, s.c, "GET", "/rfis", rfiID, "", q, nil)
}

func (s *RFIs) List(ctx context.Context, q Params) (*Page[RFI], error) {
	return call[Page[RFI]](ctx, s.c, "GET", "/rfis", q, nil)
}

func (s *RFIs) All(ctx context.Context, q Params) iter.Seq2[RFI, error] {
	return paginate[RFI](ctx, s.c, "/rfis", q)
}

// Respond answers an open request: information, response_fields or document_ids, or cannot_respond on its own.
func (s *RFIs) Respond(ctx context.Context, rfiID string, body Params) (*Record, error) {
	return withID[Record](ctx, s.c, "PATCH", "/rfis", rfiID, "", nil, body)
}

// Documents stores KYC files.
type Documents struct{ c *Client }

// Upload takes entity_id, description, file (base64) and more.
func (s *Documents) Upload(ctx context.Context, body Params) (*Record, error) {
	return call[Record](ctx, s.c, "POST", "/documents", nil, body)
}

// Cards. Card answers are Records: they can hold a card number and CVV, which must never be logged or stored.
type Cards struct{ c *Client }

// CreateDisposable makes a single-use card. Each call debits a fee and is not idempotent: after a failure, list the
// account's cards before you try again.
func (s *Cards) CreateDisposable(ctx context.Context, body Params) (*Record, error) {
	return call[Record](ctx, s.c, "POST", "/disposable-cards", nil, body)
}

// CreateVirtual makes a reusable card. Fee and retry rules as for CreateDisposable.
func (s *Cards) CreateVirtual(ctx context.Context, body Params) (*Record, error) {
	return call[Record](ctx, s.c, "POST", "/virtual-cards", nil, body)
}

// CreationFee needs "currency" in q.
func (s *Cards) CreationFee(ctx context.Context, accountID string, q Params) (*Record, error) {
	return withID[Record](ctx, s.c, "GET", "/card-creation-fee", accountID, "", q, nil)
}

// List answers with the records under "cards".
func (s *Cards) List(ctx context.Context, q Params) (*Record, error) {
	return call[Record](ctx, s.c, "GET", "/cards", q, nil)
}

func (s *Cards) All(ctx context.Context, q Params) iter.Seq2[Record, error] {
	// shortcut: Nuvion's later card pages come back empty, so ask for the most one page holds; more than 100 cards
	// need a filter by account_id until that is fixed.
	query := Params{"limit": 100}
	for k, v := range q {
		query[k] = v
	}
	return paginate[Record](ctx, s.c, "/cards", query)
}

func (s *Cards) Get(ctx context.Context, cardID string, q Params) (*Record, error) {
	return withID[Record](ctx, s.c, "GET", "/card-details", cardID, "", q, nil)
}

// Transactions answers with the records under "payments".
func (s *Cards) Transactions(ctx context.Context, cardID string, q Params) (*Record, error) {
	return withID[Record](ctx, s.c, "GET", "/card-transactions", cardID, "", q, nil)
}

func (s *Cards) AllTransactions(ctx context.Context, cardID string, q Params) iter.Seq2[Record, error] {
	v, err := id(cardID)
	if err != nil {
		return failed[Record](err)
	}
	return paginate[Record](ctx, s.c, "/card-transactions/"+v, q)
}

func (s *Cards) Freeze(ctx context.Context, cardID string, body Params) (*Record, error) {
	return withID[Record](ctx, s.c, "PATCH", "/card-details", cardID, "/freeze", nil, optional(body))
}

func (s *Cards) Unfreeze(ctx context.Context, cardID string, body Params) (*Record, error) {
	return withID[Record](ctx, s.c, "PATCH", "/card-details", cardID, "/unfreeze", nil, optional(body))
}

// Reassign moves the card to another account ("account_id") of the same entity.
func (s *Cards) Reassign(ctx context.Context, cardID string, body Params) (*Record, error) {
	return withID[Record](ctx, s.c, "PATCH", "/cards", cardID, "/account", nil, body)
}

// Delete cannot be undone.
func (s *Cards) Delete(ctx context.Context, cardID string, body Params) (*Record, error) {
	return withID[Record](ctx, s.c, "DELETE", "/card-details", cardID, "", nil, optional(body))
}

// CardFundingAccount funds just-in-time card transactions. Beta, sandbox only.
type CardFundingAccount struct{ c *Client }

func (s *CardFundingAccount) Create(ctx context.Context, body Params) (*Record, error) {
	return call[Record](ctx, s.c, "POST", "/card-funding-account", nil, body)
}

func (s *CardFundingAccount) Update(ctx context.Context, accountID string, body Params) (*Record, error) {
	return withID[Record](ctx, s.c, "PATCH", "/card-funding-account", accountID, "", nil, body)
}

// BusinessCategories lists the categories a business can have.
type BusinessCategories struct{ c *Client }

// List gives every category in one answer (about 80 KB), so cache it.
func (s *BusinessCategories) List(ctx context.Context, q Params) (any, error) {
	var out any
	err := s.c.Request(ctx, "GET", "/business-categories", q, nil, &out)
	return out, err
}

// Webhooks manages endpoints and their delivery logs. To check an incoming event, use VerifyWebhook.
type Webhooks struct{ c *Client }

// Create answers with Secret this one time.
func (s *Webhooks) Create(ctx context.Context, p *WebhookParams) (*Webhook, error) {
	return call[Webhook](ctx, s.c, "POST", "/entity-webhooks", nil, p)
}

func (s *Webhooks) Get(ctx context.Context, webhookID string, q Params) (*Webhook, error) {
	return withID[Webhook](ctx, s.c, "GET", "/entity-webhooks", webhookID, "", q, nil)
}

func (s *Webhooks) List(ctx context.Context, q Params) (*Page[Webhook], error) {
	return call[Page[Webhook]](ctx, s.c, "GET", "/entity-webhooks", q, nil)
}

func (s *Webhooks) All(ctx context.Context, q Params) iter.Seq2[Webhook, error] {
	return paginate[Webhook](ctx, s.c, "/entity-webhooks", q)
}

func (s *Webhooks) Update(ctx context.Context, webhookID string, p *WebhookParams) (*Webhook, error) {
	return withID[Webhook](ctx, s.c, "PATCH", "/entity-webhooks", webhookID, "", nil, p)
}

// Delete takes entity_id in the body: Nuvion ignores it in the query on a DELETE.
func (s *Webhooks) Delete(ctx context.Context, webhookID string, body Params) (*Record, error) {
	return withID[Record](ctx, s.c, "DELETE", "/entity-webhooks", webhookID, "", nil, optional(body))
}

// Test sends one test delivery: entity_webhook_id, event_group, event_name.
func (s *Webhooks) Test(ctx context.Context, body Params) (*WebhookLog, error) {
	return call[WebhookLog](ctx, s.c, "POST", "/webhook-tests", nil, body)
}

// Logs gives delivery attempts, newest first.
func (s *Webhooks) Logs(ctx context.Context, q Params) (*Page[WebhookLog], error) {
	return call[Page[WebhookLog]](ctx, s.c, "GET", "/webhook-logs", q, nil)
}

func (s *Webhooks) AllLogs(ctx context.Context, q Params) iter.Seq2[WebhookLog, error] {
	return paginate[WebhookLog](ctx, s.c, "/webhook-logs", q)
}
