package nuvion

import (
	"context"
	"errors"
	"iter"
)

// Transfers move money out of (and, for reading, into) the entity's accounts.
type Transfers struct{ c *Client }

// Create sends money. It is sent once and never retried. Prefer Send, which finds out what happened when the answer
// is lost.
func (s *Transfers) Create(ctx context.Context, p *TransferParams) (*Transfer, error) {
	return call[Transfer](ctx, s.c, "POST", "/transfers", nil, p)
}

// Get also takes the id of an inflow, such as the id in an inflows.completed webhook.
func (s *Transfers) Get(ctx context.Context, transferID string, q Params) (*Transfer, error) {
	return withID[Transfer](ctx, s.c, "GET", "/transfers", transferID, "", q, nil)
}

// List filters include type (inflow, outflow), status, account_id and unique_reference.
func (s *Transfers) List(ctx context.Context, q Params) (*Page[Transfer], error) {
	return call[Page[Transfer]](ctx, s.c, "GET", "/transfers", q, nil)
}

func (s *Transfers) All(ctx context.Context, q Params) iter.Seq2[Transfer, error] {
	return paginate[Transfer](ctx, s.c, "/transfers", q)
}

const sendAttempts = 3

// Send sends money at most once, and finds out what happened when the answer is lost. Prefer it to Create.
//
//   - No answer, a timeout, a 429 or a 5xx: sends again with the same UniqueReference, up to 3 times with backoff.
//     Nuvion refuses a second transfer with a reference it has seen, so this cannot pay twice.
//   - A 409 for that reference: returns the transfer that already has it, if its account, amount, currency and
//     payment type match; otherwise a *TransferReferenceConflictError.
//   - Still no answer: looks the reference up, returns the transfer if it exists, and otherwise a
//     *TransferOutcomeUnknownError.
//   - Any other error (a 4xx refusal) is returned as it came, and nothing was sent.
//
// The transfer may be one that already failed: check Status. Use a new UniqueReference for each payment and save it
// before calling.
func (s *Transfers) Send(ctx context.Context, p *TransferParams) (*Transfer, error) {
	if p == nil || p.UniqueReference == "" {
		return nil, errors.New("nuvion: UniqueReference is required: it is what stops a resend from paying twice")
	}
	for attempt := 1; ; attempt++ {
		t, err := s.Create(ctx, p)
		if err == nil {
			return t, nil
		}
		var api *APIError
		var conn *ConnectionError
		isAPI := errors.As(err, &api)
		duplicate := isAPI && api.IsDuplicate()
		unknown := errors.As(err, &conn) || (isAPI && api.IsOutcomeUnknown())
		if !duplicate && !unknown {
			return nil, err
		}
		if unknown && attempt < sendAttempts && s.c.wait(ctx, attempt, "") == nil {
			continue
		}
		return s.settle(ctx, p, err, duplicate)
	}
}

// settle looks the reference up after a create that may have gone through.
func (s *Transfers) settle(ctx context.Context, p *TransferParams, cause error, duplicate bool) (*Transfer, error) {
	q := Params{"unique_reference": p.UniqueReference, "limit": 10}
	if p.EntityID != "" {
		q["entity_id"] = p.EntityID
	}
	list, err := s.List(ctx, q)
	if err == nil {
		for _, t := range list.Data {
			if t.UniqueReference != p.UniqueReference || t.Type == "inflow" {
				continue
			}
			if t.AccountID != p.AccountID || t.Amount != p.Amount || t.Currency != p.Currency ||
				(t.PaymentType != "" && t.PaymentType != p.PaymentType) {
				return nil, &TransferReferenceConflictError{Transfer: &t}
			}
			return &t, nil
		}
	}
	if duplicate {
		return nil, cause
	}
	return nil, &TransferOutcomeUnknownError{UniqueReference: p.UniqueReference, Err: cause}
}
