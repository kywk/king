package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"king/backend/store"
)

func main() {
	if err := run(); err != nil {
		// Never expose pgx errors, connection strings or manifest values.
		for _, safe := range []error{store.ErrVersion, store.ErrReview, store.ErrNoAdmin, store.ErrManifest} {
			if errors.Is(err, safe) {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
		}
		fmt.Fprintln(os.Stderr, "king-db failed: check arguments, input files and management database")
		os.Exit(1)
	}
}

func run() error {
	approve := flag.Bool("approve-production", false, "acknowledge reviewed production flag change")
	flag.Parse()
	mode := flag.Arg(0)
	if !((mode == "migrate" && flag.NArg() == 1) || ((mode == "validate" || mode == "preview" || mode == "apply") && flag.NArg() == 3)) {
		fmt.Fprintln(os.Stderr, "king-db migrate | king-db [-approve-production] validate|preview|apply policy.json manifest.json")
		return errors.New("usage")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db, err := store.Open(ctx, os.Getenv("KING_DATABASE_URL"))
	if err != nil {
		return err
	}
	defer db.Close()
	if mode == "migrate" {
		return db.Migrate(ctx)
	}
	opts := store.ImportOptions{Actor: os.Getenv("KING_IMPORT_ACTOR"), Apply: mode == "apply", ApproveProduction: *approve, HasSecret: func(k string) bool { return store.ValidCredential(os.Getenv(k)) }}
	var m store.Manifest
	for i, dst := range []any{&opts.Policy, &m} {
		data, err := os.ReadFile(flag.Arg(i + 1))
		if err != nil {
			return err
		}
		if err = store.DecodeConfig(data, dst); err != nil {
			return err
		}
	}
	changes, err := db.Import(ctx, m, opts)
	if err != nil {
		return err
	}
	if mode != "validate" {
		for _, line := range changes {
			fmt.Println(line)
		}
	}
	fmt.Printf("%s version=%d changes=%d\n", mode, m.Version, len(changes))
	return nil
}
