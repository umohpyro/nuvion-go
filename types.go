package nuvion

// Records list the fields the SDK and its callers rely on. Nuvion sends more: to read them, call Client.Request
// with your own struct or a map. Amounts are integers in the smallest currency unit, times are Unix milliseconds.

// Pagination holds a list's cursors.
type Pagination struct {
	HasNext        bool   `json:"has_next"`
	HasPrevious    bool   `json:"has_previous"`
	Limit          int    `json:"limit"`
	NextCursor     string `json:"next_cursor"`
	PreviousCursor string `json:"previous_cursor"`
}

// Page is one page of a list.
type Page[T any] struct {
	Data []T `json:"data"`
	Meta struct {
		Pagination Pagination `json:"pagination"`
	} `json:"meta"`
}

type Balance struct {
	Available int64 `json:"available"`
	Current   int64 `json:"current"`
}

type Account struct {
	ID          string  `json:"id"`
	EntityID    string  `json:"entity_id"`
	Type        string  `json:"type"`
	Currency    string  `json:"currency"`
	DisplayName string  `json:"display_name"`
	NuvionBAN   string  `json:"nuvion_ban"`
	Status      string  `json:"status"`
	Balance     Balance `json:"balance"`
	Created     int64   `json:"created"`
	Updated     int64   `json:"updated"`
}

// AccountResult is the answer to Accounts.Create and Accounts.Get.
type AccountResult struct {
	Account        Account          `json:"account"`
	Entity         map[string]any   `json:"entity"`
	AccountDetails []AccountDetails `json:"account_details"`
}

type AccountParams struct {
	EntityID    string         `json:"entity_id,omitempty"`
	Type        string         `json:"type,omitempty"`
	Currency    string         `json:"currency,omitempty"`
	DisplayName string         `json:"display_name,omitempty"`
	Status      string         `json:"status,omitempty"`
	Meta        map[string]any `json:"meta,omitempty"`
	Config      map[string]any `json:"config,omitempty"`
}

type Statement struct {
	AccountID       string           `json:"account_id"`
	AccountCurrency string           `json:"account_currency"`
	Period          map[string]any   `json:"period"`
	Balances        map[string]any   `json:"balances"`
	Transactions    []map[string]any `json:"transactions"`
	Pagination      Pagination       `json:"pagination"`
}

type AccountDetails struct {
	ID              string `json:"id"`
	AccountID       string `json:"account_id"`
	EntityID        string `json:"entity_id"`
	Status          string `json:"status"`
	Currency        string `json:"currency"`
	AccountNumber   string `json:"account_number"`
	BeneficiaryName string `json:"beneficiary_name"`
}

type AccountDetailsParams struct {
	EntityID  string `json:"entity_id,omitempty"`
	AccountID string `json:"account_id"`
	AssetType string `json:"asset_type,omitempty"` // for a stablecoin account
	Chain     string `json:"chain,omitempty"`
}

type Counterparty struct {
	ID       string         `json:"id"`
	EntityID string         `json:"entity_id"`
	Type     string         `json:"type"`
	Nickname string         `json:"nickname"`
	Status   string         `json:"status"`
	Profile  map[string]any `json:"profile"`
}

type CounterpartyParams struct {
	EntityID string         `json:"entity_id,omitempty"`
	Type     string         `json:"type,omitempty"` // individual or business
	Nickname string         `json:"nickname,omitempty"`
	Profile  map[string]any `json:"profile,omitempty"`
	Meta     map[string]any `json:"meta,omitempty"`
}

type PaymentDetail struct {
	ID                string `json:"id"`
	PaymentMethod     string `json:"payment_method"`
	Currency          string `json:"currency"`
	CounterpartyID    string `json:"counterparty_id"`
	AccountHolderName string `json:"account_holder_name"`
}

type PaymentDetailParams struct {
	EntityID string `json:"entity_id,omitempty"`
	// PaymentMethod is bank-transfer, momo-transfer, stablecoin-transfer, book-transfer or wallet-transfer
	// (Zelle, Alipay).
	PaymentMethod     string `json:"payment_method,omitempty"`
	Currency          string `json:"currency,omitempty"`
	AccountHolderName string `json:"account_holder_name,omitempty"`
	CounterpartyID    string `json:"counterparty_id,omitempty"`
	Country           string `json:"country,omitempty"`
	Scheme            string `json:"scheme,omitempty"`
	AccountNumber     string `json:"account_number,omitempty"`
	SortCode          string `json:"sort_code,omitempty"`
	IBAN              string `json:"iban,omitempty"`
	BankCode          string `json:"bank_code,omitempty"`
	BankName          string `json:"bank_name,omitempty"`
	PhoneNumber       string `json:"phone_number,omitempty"`
	WalletAddress     string `json:"wallet_address,omitempty"`
	BlockchainNetwork string `json:"blockchain_network,omitempty"`
	// Zelle: an email address, or a phone number as +1 and 10 digits.
	WalletIdentifier     string `json:"wallet_identifier,omitempty"`
	WalletIdentifierType string `json:"wallet_identifier_type,omitempty"`
}

type FXQuote struct {
	ID         string  `json:"id"`
	From       string  `json:"from"`
	To         string  `json:"to"`
	AmountFrom int64   `json:"amount_from"`
	AmountTo   int64   `json:"amount_to"`
	Rate       float64 `json:"rate"`
	Quote      struct {
		Status    string `json:"status"`
		ExpiresAt int64  `json:"expires_at"`
		ValidFor  int64  `json:"valid_for"`
	} `json:"quote"`
}

// FXQuoteParams takes one of AmountFrom or AmountTo.
type FXQuoteParams struct {
	EntityID     string `json:"entity_id,omitempty"`
	FromCurrency string `json:"from_currency"`
	ToCurrency   string `json:"to_currency"`
	AmountFrom   int64  `json:"amount_from,omitempty"`
	AmountTo     int64  `json:"amount_to,omitempty"`
	AccountID    string `json:"account_id,omitempty"`
}

type Transfer struct {
	ID              string `json:"id"`
	Amount          int64  `json:"amount"`
	Currency        string `json:"currency"`
	UniqueReference string `json:"unique_reference"`
	AccountID       string `json:"account_id"`
	EntityID        string `json:"entity_id"`
	Status          string `json:"status"` // such as new, pending, successful, failed
	StatusReason    string `json:"status_reason"`
	Type            string `json:"type"` // inflow or outflow
	PaymentType     string `json:"payment_type"`
	Narration       string `json:"narration"`
	Created         int64  `json:"created"`
	Updated         int64  `json:"updated"`
}

type TransferParams struct {
	EntityID        string `json:"entity_id,omitempty"`
	AccountID       string `json:"account_id"`
	CounterpartyID  string `json:"counterparty_id,omitempty"`
	PaymentDetailID string `json:"payment_detail_id,omitempty"`
	Amount          int64  `json:"amount"`
	Currency        string `json:"currency"`
	// PaymentType picks the rail: bank-transfer, momo-transfer, stablecoin-transfer, book-transfer or
	// wallet-transfer (Zelle, Alipay).
	PaymentType string `json:"payment_type"`
	Narration   string `json:"narration,omitempty"`
	// UniqueReference, at most 100 characters, is the only idempotency control: a reused one returns 409.
	UniqueReference string         `json:"unique_reference"`
	FXQuoteID       string         `json:"fx_quote_id,omitempty"`
	Meta            map[string]any `json:"meta,omitempty"`
}

type FundingSession struct {
	ID              string `json:"id"`
	Status          string `json:"status"`
	Amount          int64  `json:"amount"`
	Currency        string `json:"currency"`
	AccountID       string `json:"account_id"`
	UniqueReference string `json:"unique_reference"`
	CheckoutURL     string `json:"checkout_url"`
	Created         int64  `json:"created"`
	Updated         int64  `json:"updated"`
}

type FundingSessionParams struct {
	EntityID        string         `json:"entity_id,omitempty"`
	AccountID       string         `json:"account_id"`
	Amount          int64          `json:"amount"`
	UniqueReference string         `json:"unique_reference"`
	FundingType     string         `json:"funding_type,omitempty"` // open-banking, momo, interac or crypto
	Currency        string         `json:"currency,omitempty"`
	CountryCode     string         `json:"country_code,omitempty"`
	RedirectURL     string         `json:"redirect_url,omitempty"` // HTTPS; required for open banking and crypto
	Narration       string         `json:"narration,omitempty"`
	Meta            map[string]any `json:"meta,omitempty"`
}

type Entity struct {
	ID           string `json:"id"`
	Type         string `json:"type"`
	Name         string `json:"name"`
	Status       string `json:"status"`
	ParentEntity string `json:"parent_entity"`
}

// EntityResult is the answer to Entities.Get.
type EntityResult struct {
	Entity   Entity         `json:"entity"`
	Person   map[string]any `json:"person"`
	Business map[string]any `json:"business"`
}

type Webhook struct {
	ID            string         `json:"id"`
	EntityID      string         `json:"entity_id"`
	URL           string         `json:"url"`
	Status        string         `json:"status"`
	Description   string         `json:"description"`
	EnabledEvents map[string]any `json:"enabled_events"`
	// Secret is only in the answer to Create (or a rotate_secret update). Store it: Nuvion never shows it again.
	Secret string `json:"secret"`
}

type WebhookParams struct {
	EntityID      string         `json:"entity_id,omitempty"`
	URL           string         `json:"url,omitempty"` // HTTPS
	ExpiresIn     int64          `json:"expires_in,omitempty"`
	EnabledEvents map[string]any `json:"enabled_events,omitempty"` // {"all": true}, or groups
	Description   string         `json:"description,omitempty"`
}

type WebhookLog struct {
	ID              string `json:"id"`
	EventID         string `json:"event_id"`
	EntityWebhookID string `json:"entity_webhook_id"`
	URL             string `json:"url"`
	Request         struct {
		Headers map[string]any `json:"headers"`
		Body    any            `json:"body"`
	} `json:"request"`
	Response struct {
		Data   any `json:"data"`
		Status int `json:"status"`
	} `json:"response"`
}

type BankCode struct {
	BankName string `json:"bank_name"`
	BankCode string `json:"bank_code"`
	SwiftBIC string `json:"swift_bic"`
}

type RFI struct {
	ID           string `json:"id"`
	EntityID     string `json:"entity_id"`
	Type         string `json:"type"`
	Status       string `json:"status"`
	Category     string `json:"category"`
	Description  string `json:"description"`
	ResourceType string `json:"resource_type"`
	ResourceID   string `json:"resource_id"`
}
