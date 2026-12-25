package nuvion_test

// The README's examples. They have no Output, so go test compiles them without calling Nuvion.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"

	nuvion "github.com/umohpyro/nuvion-go"
)

var ctx = context.Background()

func Example() {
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
}

func ExampleTransfers_Send() {
	var client *nuvion.Client
	transfer, err := client.Transfers.Send(ctx, &nuvion.TransferParams{
		AccountID:       "account id",
		CounterpartyID:  "counterparty id",
		PaymentDetailID: "payment detail id",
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
}

func ExampleVerifyWebhook() {
	var client *nuvion.Client
	http.HandleFunc("/webhooks/nuvion", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20)) // the raw bytes
		if err != nil {
			http.Error(w, "bad body", http.StatusBadRequest)
			return
		}
		event, err := nuvion.VerifyWebhook(body, r.Header, os.Getenv("NUVION_WEBHOOK_SECRET"))
		if err != nil {
			http.Error(w, "bad signature", http.StatusBadRequest)
			return
		}
		record, err := client.RetrieveEventRecord(r.Context(), event) // act on this, not the event body
		if err != nil {
			http.Error(w, "try again", http.StatusInternalServerError)
			return
		}
		log.Println(event.Event, record)
	})
}
