# Nuvion for Go

> **Unofficial** project, not endorsed by Nuvion.

Go client for the [Nuvion API](https://docs.nuvion.co). Standard library only, Go 1.23 or later.

```sh
go get github.com/umohpyro/nuvion-go
```

The import name is `nuvion`: `import nuvion "github.com/umohpyro/nuvion-go"`.

```go
client, err := nuvion.New(nuvion.Config{
	APIKey:      os.Getenv("NUVION_API_KEY"), // a secret key
	Environment: nuvion.Sandbox,              // required: Sandbox or Production
})
if err != nil {
	log.Fatal(err)
}
for account, err := range client.Accounts.All(ctx, nil) {
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(account.Currency, account.Balance.Available) // smallest unit
}
```

## Send money once

`Transfers.Send` resends with the same `UniqueReference` when an answer is lost, so it cannot pay twice.

```go
transfer, err := client.Transfers.Send(ctx, &nuvion.TransferParams{
	AccountID:       accountID,
	CounterpartyID:  counterpartyID,
	PaymentDetailID: paymentDetailID,
	Amount:          10000, // 100.00
	Currency:        "GBP",
	PaymentType:     "bank-transfer",
	Narration:       "Invoice 1042",
	UniqueReference: "invoice-1042", // save it before calling
})

var refused *nuvion.APIError
var unknown *nuvion.TransferOutcomeUnknownError
switch {
case errors.As(err, &unknown):
	// Send again later with the same UniqueReference, never a new one.
case errors.As(err, &refused):
	log.Println(refused.Type, refused.Message, refused.RequestID)
case err == nil:
	log.Println(transfer.ID, transfer.Status) // it may already be "failed"
}
```

## Webhooks

```go
body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20)) // the raw bytes
// ...
event, err := nuvion.VerifyWebhook(body, r.Header, os.Getenv("NUVION_WEBHOOK_SECRET"))
// ...
record, err := client.RetrieveEventRecord(r.Context(), event) // act on this, not the event body
```

## What it covers

`Accounts`, `AccountDetails`, `Counterparties`, `PaymentDetails`, `FXQuotes`, `Transfers`, `FundingSessions`,
`Entities`, `BankCodes`, `RFIs`, `Documents`, `Cards`, `CardFundingAccount`, `BusinessCategories`, `Webhooks`.
`client.Request` reaches anything else, and reads fields the record types leave out.

- Reads are retried on 408, 429, 5xx and network failures. Writes are sent once.
- Amounts are integers in the smallest currency unit; anything else is refused before sending.
- Lists: `All` is an iterator over every page.

## Tests

```sh
go test ./...
NUVION_API_KEY=<sandbox secret key> go run ./internal/smoke
```

Not exercised against the sandbox: entity create and update, submit for review, document upload, RFI respond, card
writes, the card funding account and the Interac funding session update.

## Other Nuvion SDKs and tools

| SDK | Language | Package |
|---|---|---|
| [`nuvion-node`](https://github.com/umohpyro/nuvion-node) | TypeScript and JavaScript (Node.js) | [`@umohpyro/nuvion`](https://www.npmjs.com/package/@umohpyro/nuvion) on npm: `npm install @umohpyro/nuvion` |
| [`nuvion-php`](https://github.com/umohpyro/nuvion-php) | PHP | [`umohpyro/nuvion`](https://packagist.org/packages/umohpyro/nuvion) on Packagist: `composer require umohpyro/nuvion` |
| [`nuvion-python`](https://github.com/umohpyro/nuvion-python) | Python (sync and async) | [`umohpyro-nuvion`](https://pypi.org/project/umohpyro-nuvion/) on PyPI: `pip install umohpyro-nuvion`, with a [live example](https://nuvion-python.umoh.name.ng) |
| [`nuvion-rust`](https://github.com/umohpyro/nuvion-rust) | Rust | [`nuvion-unofficial`](https://crates.io/crates/nuvion-unofficial) on crates.io: `cargo add nuvion-unofficial`, with a [live example](https://nuvion-rust.umoh.name.ng) |

Using Laravel? [`umohpyro/nuvion-laravel`](https://github.com/umohpyro/nuvion-laravel) builds open banking and bank transfer payments with verified webhooks on the PHP SDK: `composer require umohpyro/nuvion-laravel`.

Also: the [corridor tester](https://corridors.umoh.name.ng), which runs each rail in the sandbox and shows every request and response, and the [Nuvion documentation](https://docs.nuvion.co).

## Licence

[MIT](LICENSE)
