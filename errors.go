package nuvion

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
)

// APIError is Nuvion's answer when it refuses or fails a call. Read it with errors.As.
type APIError struct {
	Status  int
	Type    string // such as error_transfer_insufficient_funds
	Message string
	// Validations lists the fields Nuvion objected to, as it sent them.
	Validations []map[string]any
	RequestID   string // the x-request-id header, to quote to Nuvion support
}

func (e *APIError) Error() string {
	return fmt.Sprintf("nuvion: %d %s: %s", e.Status, e.Type, e.Message)
}

// IsDuplicate reports a 409: the reference was already used. Look a transfer up by its unique_reference.
func (e *APIError) IsDuplicate() bool { return e.Status == http.StatusConflict }

// IsOutcomeUnknown reports a 408, 429 or 5xx: Nuvion may or may not have acted.
func (e *APIError) IsOutcomeUnknown() bool { return retryable(e.Status) }

func apiError(status int, requestID string, kind, message, validations any) *APIError {
	e := &APIError{Status: status, RequestID: requestID}
	e.Type, _ = kind.(string)
	var ok bool
	if e.Message, ok = message.(string); !ok {
		e.Message = fmt.Sprintf("Nuvion returned HTTP %d.", status)
	}
	// Name the fields Nuvion objected to: that is what makes a refusal fixable.
	var fields []string
	list, _ := validations.([]any)
	for _, item := range list {
		v, ok := item.(map[string]any)
		if !ok {
			continue
		}
		e.Validations = append(e.Validations, v)
		for field, detail := range v {
			d, _ := detail.(map[string]any)
			why := "invalid"
			if s, ok := d["message"].(string); ok && s != "" {
				why = s
			} else if s, ok := d["type"].(string); ok && s != "" {
				why = s
			}
			fields = append(fields, field+": "+why)
		}
	}
	if len(fields) > 0 {
		slices.Sort(fields)
		e.Message += " (" + strings.Join(fields, "; ") + ")"
	}
	return e
}

// ConnectionError means no answer came back. For a write, Nuvion may or may not have acted, so look the record up
// (a transfer by its unique_reference) before sending it again.
type ConnectionError struct {
	Method, Path string
	Err          error
}

func (e *ConnectionError) Error() string {
	msg := fmt.Sprintf("nuvion: %s %s got no answer from Nuvion: %v", e.Method, e.Path, e.Err)
	if e.Method != http.MethodGet {
		msg += ". Nuvion may have acted: look the record up before sending it again."
	}
	return msg
}

func (e *ConnectionError) Unwrap() error { return e.Err }

// TransferOutcomeUnknownError means Transfers.Send could not learn whether the transfer was made. Send again later
// with the same unique_reference (Nuvion refuses a second transfer with it), never with a new one.
type TransferOutcomeUnknownError struct {
	UniqueReference string
	Err             error
}

func (e *TransferOutcomeUnknownError) Error() string {
	return "nuvion: could not confirm the transfer " + e.UniqueReference +
		". Send it again later with the same unique_reference, never a new one."
}

func (e *TransferOutcomeUnknownError) Unwrap() error { return e.Err }

// TransferReferenceConflictError means the unique_reference given to Transfers.Send already belongs to a transfer
// with a different account, amount, currency or payment type: a bug in the caller. One reference per payment.
type TransferReferenceConflictError struct {
	Transfer *Transfer // the existing one
}

func (e *TransferReferenceConflictError) Error() string {
	return "nuvion: the unique_reference " + e.Transfer.UniqueReference + " is already used by a different transfer"
}
