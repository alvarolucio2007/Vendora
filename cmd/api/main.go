// Package main is the executable entry point for Vendora.
package main

import (
	"context"
	"log"
	"os"
	"time"

	"github.com/alvarolucio2007/vendora/internal/app"
	"github.com/alvarolucio2007/vendora/internal/platform"
)

func main() {
	log.Println("Starting app")

	if err := app.LoadEnvOptional(".env"); err != nil {
		log.Fatalf("%s", err.Error())
	}
	symmetricKey := []byte(os.Getenv("PASETO_KEY"))
	dbURL := os.Getenv("DATABASE_URL")
	log.Println("trying to connect to DB")
	db, err := platform.NewPostgresConn(dbURL, 20, 10, time.Minute)
	if err != nil {
		log.Fatalf("%s", err.Error())
	}
	defer func() { db.Close() }()
	log.Println("db connection successful")
	log.Println("trying to connect to mongoDB")
	mongoURL := os.Getenv("MONGO_URL")
	mongoDBName := os.Getenv("MONGO_DB_NAME")
	mongoCollname := os.Getenv("MONGO_COLL_NAME")
	mdb, err := platform.NewMongoConn(mongoURL)
	if err != nil {
		log.Fatalf("main: error while connecting to mongo %v", err)
		os.Exit(1)
	}
	defer func() {
		if err := mdb.Disconnect(context.Background()); err != nil {
			log.Fatalf("main: error while closing mongo conn %v", err)
		}
	}()
	mColl := platform.ConnToCollection(mdb, mongoDBName, mongoCollname)
	err = platform.EnsureProductIndexes(context.Background(), mColl)
	if err != nil {
		log.Fatalf("error while indexing mongodb database %v", err)
	}

	log.Println("mongoDB connection successful")
	log.Println("trying to connect to NATS")
	natsURL := os.Getenv("NATS_URL")
	nats, jetstream, err := platform.ConnectNats(context.Background(), natsURL)
	if err != nil {
		log.Fatalf("error while connecting to NATS: %v", err)
	}
	if err := platform.EnsureNatsJetStream(context.Background(), jetstream); err != nil {
		log.Fatalf("error while ensuring NATS jetstream %v", err)
	}
	defer func() { nats.Close() }()
	otelAddr := os.Getenv("OTEL_ENDPOINT")
	if otelAddr == "" {
		otelAddr = "localhost:4317"
	}
	tp, err := platform.InitTracer(context.Background(), otelAddr, "vendora-api")
	if err != nil {
		log.Println("failed to initialize tracer", "error", err)
		os.Exit(1)
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := tp.Shutdown(shutdownCtx); err != nil {
			log.Println("failed to shutdown tracer", "error", err)
		}
	}()
	log.Println("trying to start server")
	addr := os.Getenv("SERVER_ADDR")
	app, err := app.New(db, mColl, jetstream, symmetricKey)
	if err != nil {
		log.Fatalf("%s", err.Error())
	}
	if err := app.Handler.Run(app.Handler.Mount(), addr); err != nil {
		log.Fatalf("%s", err.Error())
	}

}
