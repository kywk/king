// Local, volatile IAM contract simulator. Use only synthetic account aliases.
// KING_SECRET_IAM=<test bearer> go run ./cmd/iam-sim
package main

import (
	"log"
	"net/http"
	"os"

	"king/backend/iam"
)

func main() {
	secret := os.Getenv("KING_SECRET_IAM")
	if secret == "" {
		log.Fatal("set KING_SECRET_IAM")
	}
	log.Fatal(http.ListenAndServe("127.0.0.1:19801", iam.Simulator(secret)))
}
