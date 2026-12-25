package nuvion

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
)

const defaultTolerance = 5 * time.Minute

var hex64 = regexp.MustCompile(`^[0-9a-f]{64}$`)

// SignatureError means a webhook failed verification: missing headers, a wrong signature, or an old timestamp.
type SignatureError struct{ Reason string }

func (e *SignatureError) Error() string { return "nuvion: " + e.Reason }

// Event is a verified webhook body.
type Event struct {
	Event string         `json:"event"` // <group>.<name>, such as inflows.completed
	Data  map[string]any `json:"data"`
}

// VerifyOptions tune VerifyWebhook. The zero value is right for a live receiver.
type VerifyOptions struct {
	Tolerance time.Duration // how old or far ahead the timestamp may be: 0 means 5 minutes, negative skips it
	Now       time.Time     // zero means time.Now()
}

// VerifyWebhook checks that a webhook came from Nuvion and returns its body. Nuvion signs "{timestamp}.{raw body}"
// with HMAC-SHA256, keyed with the whole secret (including nv_wsk_).
//
// Pass the raw body exactly as received (io.ReadAll of the request body), never re-encoded JSON. A valid signature
// proves who sent the event, not that it is current: fetch the record before acting.
func VerifyWebhook(rawBody []byte, header http.Header, secret string, opts ...VerifyOptions) (*Event, error) {
	var o VerifyOptions
	if len(opts) > 0 {
		o = opts[0]
	}
	timestamp := headerValue(header, "x-nuvion-event-timestamp")
	signature := headerValue(header, "x-nuvion-event-signature")
	if timestamp == "" || signature == "" {
		return nil, &SignatureError{"the Nuvion signature headers are missing"}
	}
	if !VerifySignature(rawBody, timestamp, signature, secret) {
		return nil, &SignatureError{"the signature does not match: wrong secret, or the body was changed"}
	}
	if o.Tolerance >= 0 {
		if o.Tolerance == 0 {
			o.Tolerance = defaultTolerance
		}
		if o.Now.IsZero() {
			o.Now = time.Now()
		}
		sent, ok := parseTime(timestamp)
		if !ok || o.Now.Sub(sent).Abs() > o.Tolerance {
			return nil, &SignatureError{"the event timestamp is outside the allowed window"}
		}
	}
	var event Event
	if !strings.HasPrefix(strings.TrimSpace(string(rawBody)), "{") || json.Unmarshal(rawBody, &event) != nil {
		return nil, &SignatureError{"the signed body is not a JSON object"}
	}
	return &event, nil
}

// VerifySignature is the signature check alone, in constant time. Use the timestamp header exactly as received.
func VerifySignature(rawBody []byte, timestamp, signature, secret string) bool {
	if secret == "" || timestamp == "" || !hex64.MatchString(signature) {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp + "."))
	mac.Write(rawBody)
	return hmac.Equal([]byte(hex.EncodeToString(mac.Sum(nil))), []byte(signature))
}

// headerValue also reads a header map whose keys were not canonicalised.
func headerValue(h http.Header, name string) string {
	if v := h.Get(name); v != "" {
		return v
	}
	for k, v := range h {
		if strings.EqualFold(k, name) && len(v) > 0 {
			return v[0]
		}
	}
	return ""
}

// parseTime reads an ISO 8601 time. Without an offset it is UTC.
func parseTime(value string) (time.Time, bool) {
	v := strings.ToUpper(strings.Replace(strings.TrimSpace(value), " ", "T", 1))
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999Z0700", "2006-01-02T15:04:05.999999999"} {
		if t, err := time.Parse(layout, v); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// RetrieveEventRecord fetches Nuvion's current record for a verified event: a *Transfer for inflows and outflows,
// a *FundingSession, *AccountResult, account details or *EntityResult for theirs. A signature proves who sent an
// event, not that it is current or that it is for you, so act on this record rather than the event body.
func (c *Client) RetrieveEventRecord(ctx context.Context, e *Event) (any, error) {
	group, _, _ := strings.Cut(e.Event, ".")
	d := e.Data
	// accounts.created and account_details.created nest the record one level down. Transfer events also carry an
	// `account`, a summary of the account the money moved in, so the unwrap is only for these two groups.
	nested := map[string]string{"accounts": "account", "account_details": "account_details"}[group]
	if inner, ok := d[nested].(map[string]any); ok {
		d = inner
	}
	record, _ := d["id"].(string)
	if group == "funding_sessions" {
		if v, ok := d["funding_session_id"].(string); ok && v != "" {
			record = v
		}
	}
	if record == "" {
		return nil, fmt.Errorf("nuvion: the %s event carries no record id (a test event carries only webhook_id)", e.Event)
	}
	q := Params{}
	if v, ok := d["entity_id"].(string); ok && group != "entities" {
		q["entity_id"] = v
	}
	switch group {
	case "inflows", "outflows":
		return c.Transfers.Get(ctx, record, q)
	case "funding_sessions":
		return c.FundingSessions.Get(ctx, record, q)
	case "accounts":
		return c.Accounts.Get(ctx, record, q)
	case "account_details":
		return c.AccountDetails.Get(ctx, record, q)
	case "entities":
		return c.Entities.Get(ctx, record)
	}
	return nil, fmt.Errorf("nuvion: this release cannot fetch the record of a %s event", e.Event)
}
