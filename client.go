// Package nuvion is an unofficial client for the Nuvion API (https://docs.nuvion.co).
package nuvion

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Version of this SDK, sent in the User-Agent.
const Version = "0.1.0"

// Environment picks the Nuvion host. There is no default: both issue keys that start with nv_live_, so the key
// cannot say which one it is for.
type Environment string

const (
	Sandbox    Environment = "sandbox"
	Production Environment = "production"
)

var hosts = map[Environment]string{
	Sandbox:    "https://api.nuvion.dev",
	Production: "https://api.nuvion.co",
}

var printable = regexp.MustCompile(`^[!-~]+$`)

// Config holds the client's options. APIKey and Environment are required.
type Config struct {
	APIKey      string // a secret key
	Environment Environment
	APIVersion  string        // pins X-API-Version, such as "2026-02-06"; empty means Nuvion's latest
	Timeout     time.Duration // per attempt; 0 means 30s
	// MaxReadRetries is how many times a read is tried again: 0 means 2, negative means never.
	// Writes are never retried.
	MaxReadRetries int
	RetryDelay     time.Duration // first wait between retries, doubled each time; 0 means 500ms
	HTTPClient     *http.Client  // nil means a client of its own
}

// Client is the Nuvion API client. It is safe for concurrent use.
type Client struct {
	Accounts           *Accounts
	AccountDetails     *AccountDetailsService
	Counterparties     *Counterparties
	PaymentDetails     *PaymentDetails
	FXQuotes           *FXQuotes
	Transfers          *Transfers
	FundingSessions    *FundingSessions
	Entities           *Entities
	BankCodes          *BankCodes
	RFIs               *RFIs
	Documents          *Documents
	Cards              *Cards
	CardFundingAccount *CardFundingAccount
	BusinessCategories *BusinessCategories
	Webhooks           *Webhooks

	environment Environment
	baseURL     string
	// secret is a func so that printing the client with %v or %#v cannot show the key.
	secret     func() string
	apiVersion string
	timeout    time.Duration
	retries    int
	delay      time.Duration
	http       *http.Client
}

// New checks the options and returns a client.
func New(c Config) (*Client, error) {
	key := c.APIKey
	switch {
	case key == "":
		return nil, errors.New("nuvion: APIKey is required: a Nuvion secret key")
	// Nuvion answers 401 to a publishable key; say why before sending it.
	case strings.Contains(key, "_pk_"):
		return nil, errors.New("nuvion: this is a publishable key; the API needs a secret key")
	// Spaces or line breaks would break the header, or add one of their own.
	case !printable.MatchString(key):
		return nil, errors.New("nuvion: APIKey has spaces or line breaks in it; copy the key again")
	}
	host, ok := hosts[c.Environment]
	if !ok {
		return nil, errors.New("nuvion: Environment is required: nuvion.Sandbox or nuvion.Production")
	}
	if c.APIVersion != "" && !printable.MatchString(c.APIVersion) {
		return nil, errors.New("nuvion: APIVersion must be a date such as 2026-02-06")
	}
	hc := http.Client{}
	if c.HTTPClient != nil {
		hc = *c.HTTPClient
	}
	// A redirect is returned as it is, so the key and a write are never sent anywhere else.
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	n := &Client{
		environment: c.Environment,
		baseURL:     host,
		secret:      func() string { return key },
		apiVersion:  c.APIVersion,
		timeout:     c.Timeout,
		retries:     c.MaxReadRetries,
		delay:       c.RetryDelay,
		http:        &hc,
	}
	if n.timeout <= 0 {
		n.timeout = 30 * time.Second
	}
	if n.retries == 0 {
		n.retries = 2
	}
	n.retries = max(n.retries, 0)
	if n.delay <= 0 {
		n.delay = 500 * time.Millisecond
	}
	n.Accounts = &Accounts{n}
	n.AccountDetails = &AccountDetailsService{n}
	n.Counterparties = &Counterparties{n}
	n.PaymentDetails = &PaymentDetails{n}
	n.FXQuotes = &FXQuotes{n}
	n.Transfers = &Transfers{n}
	n.FundingSessions = &FundingSessions{n}
	n.Entities = &Entities{n}
	n.BankCodes = &BankCodes{n}
	n.RFIs = &RFIs{n}
	n.Documents = &Documents{n}
	n.Cards = &Cards{n}
	n.CardFundingAccount = &CardFundingAccount{n}
	n.BusinessCategories = &BusinessCategories{n}
	n.Webhooks = &Webhooks{n}
	return n, nil
}

func (c *Client) String() string { return "nuvion.Client(" + string(c.environment) + ")" }

// Params is a free-form set of query filters or body fields. A nil value is left out of a query.
type Params map[string]any

// Request sends one call and decodes the response's data into out (which may be nil). It reaches any endpoint with
// the same auth, errors and retry rules as the methods. body may be a struct, a Params or nil.
func (c *Client) Request(ctx context.Context, method, path string, query Params, body, out any) error {
	method = strings.ToUpper(method)
	var content []byte
	if body != nil {
		var err error
		if content, err = json.Marshal(body); err != nil {
			return fmt.Errorf("nuvion: cannot encode the body: %w", err)
		}
		if err := checkAmounts(content); err != nil {
			return err
		}
	}
	u := c.baseURL + path
	q := url.Values{}
	for k, v := range query {
		if v != nil {
			q.Set(k, fmt.Sprint(v))
		}
	}
	if len(q) > 0 {
		u += "?" + q.Encode()
	}

	// Writes are sent once: a retried write can move money twice or create a second record.
	attempts := 1
	if method == http.MethodGet {
		attempts += c.retries
	}
	for attempt := 1; ; attempt++ {
		status, header, payload, err := c.send(ctx, method, u, content)
		if err != nil {
			if attempt < attempts && c.wait(ctx, attempt, "") == nil {
				continue
			}
			return &ConnectionError{Method: method, Path: path, Err: err}
		}
		if retryable(status) && attempt < attempts && c.wait(ctx, attempt, header.Get("Retry-After")) == nil {
			continue
		}
		return decode(status, header.Get("X-Request-Id"), payload, out)
	}
}

func (c *Client) send(ctx context.Context, method, u string, content []byte) (int, http.Header, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	var body io.Reader
	if content != nil {
		body = bytes.NewReader(content)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return 0, nil, nil, err
	}
	// No GetBody, so the transport can never resend a body on its own.
	req.GetBody = nil
	req.Header.Set("Authorization", "Bearer "+c.secret())
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "nuvion-go/"+Version)
	if content != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.apiVersion != "" {
		req.Header.Set("X-API-Version", c.apiVersion)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return 0, nil, nil, err
	}
	defer res.Body.Close()
	payload, err := io.ReadAll(res.Body)
	if err != nil {
		return 0, nil, nil, err
	}
	return res.StatusCode, res.Header, payload, nil
}

func retryable(status int) bool { return status == 408 || status == 429 || status >= 500 }

func (c *Client) wait(ctx context.Context, attempt int, retryAfter string) error {
	// Random jitter spreads out clients that failed at the same moment.
	d := time.Duration(float64(c.delay) * math.Pow(2, float64(attempt-1)) * (0.5 + rand.Float64()/2))
	if s, err := strconv.ParseFloat(strings.TrimSpace(retryAfter), 64); err == nil && !math.IsNaN(s) {
		d = time.Duration(min(max(s, 0), 30) * float64(time.Second))
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

func decode(status int, requestID string, payload []byte, out any) error {
	var p struct {
		Data        json.RawMessage `json:"data"`
		Type        any             `json:"type"`
		Message     any             `json:"message"`
		Validations any             `json:"validations"`
	}
	bad := json.Unmarshal(payload, &p) != nil
	if status >= 200 && status < 300 {
		failed := &APIError{Status: status, RequestID: requestID, Message: "Nuvion sent a response that is not JSON."}
		if bad {
			return failed
		}
		if out == nil || len(p.Data) == 0 {
			return nil
		}
		if err := json.Unmarshal(p.Data, out); err != nil {
			failed.Message = "Nuvion sent data of an unexpected shape: " + err.Error()
			return failed
		}
		return nil
	}
	return apiError(status, requestID, p.Type, p.Message, p.Validations)
}

// maxSafeInteger is the largest integer every JSON reader keeps exactly.
const maxSafeInteger = 1<<53 - 1

// checkAmounts refuses, before anything is sent, an amount that is not an integer in the smallest currency unit.
func checkAmounts(content []byte) error {
	var v any
	d := json.NewDecoder(bytes.NewReader(content))
	d.UseNumber()
	if err := d.Decode(&v); err != nil {
		return fmt.Errorf("nuvion: cannot read the body: %w", err)
	}
	return walkAmounts(v, "", "")
}

func walkAmounts(v any, key, at string) error {
	switch x := v.(type) {
	case map[string]any:
		for k, child := range x {
			if err := walkAmounts(child, k, strings.TrimPrefix(at+"."+k, ".")); err != nil {
				return err
			}
		}
	case []any:
		for i, child := range x {
			if err := walkAmounts(child, "", at+"["+strconv.Itoa(i)+"]"); err != nil {
				return err
			}
		}
	case nil:
	default:
		if !strings.Contains(key, "amount") {
			return nil
		}
		n, ok := x.(json.Number)
		if ok {
			i, err := n.Int64()
			ok = err == nil && i <= maxSafeInteger && i >= -maxSafeInteger
		}
		if !ok {
			return fmt.Errorf("nuvion: %s must be an integer in the smallest currency unit (10000 is 100.00), not %v", at, x)
		}
	}
	return nil
}
