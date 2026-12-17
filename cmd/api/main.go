// Package main is the executable entry point for Vendora.
package main

import (
	"log"
	"os"
	"time"

	"github.com/alvarolucio2007/vendora/internal/app"
	"github.com/alvarolucio2007/vendora/internal/platform"
)

func main() {
	log.Println("Starting app")
	symmetricKey, err := app.GenerateSymmetricKey()
	if err != nil {
		log.Fatalf("%s", err.Error())
	}
	if err := app.LoadEnv(".env"); err != nil {
		log.Fatalf("%s", err.Error())
	}
	dbURL := os.Getenv("DATABASE_URL")
	log.Println("trying to connect to DB")
	db, err := platform.NewPostgresConn(dbURL, 20, 10, time.Minute)
	if err != nil {
		log.Fatalf("%s", err.Error())
	}
	log.Println("db connection successful")
	defer func() { db.Close() }()
	log.Println("trying to start server")
	addr := os.Getenv("SERVER_ADDR")
	app, err := app.New(db, symmetricKey)
	if err != nil {
		log.Fatalf("%s", err.Error())
	}
	if err := app.Handler.Run(app.Handler.Mount(), addr); err != nil {
		log.Fatalf("%s", err.Error())
	}

}
