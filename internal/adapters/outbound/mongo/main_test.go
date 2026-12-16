package mongo_test

import (
	"context"
	"log"
	"os"
	"testing"

	inMongo "github.com/alvarolucio2007/vendora/internal/adapters/outbound/mongo"

	"github.com/chenmingyong0423/go-mongox"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/mongodb"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var (
	testRepo *inMongo.ProductRepo
	testColl *mongox.Collection[inMongo.ProductDocument]
)

func TestMain(m *testing.M) {
	ctx := context.Background()
	mongoContainer, err := mongodb.Run(ctx, "mongo:9.0.8-resolute")
	if err != nil {
		log.Fatalf("unable to start mongo container: %v", err)
	}

	uri, err := mongoContainer.ConnectionString(ctx)
	if err != nil {
		log.Fatalf("unable to get connection string: %v", err)
	}

	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		log.Fatalf("unable to connect to mongo: %v", err)
	}

	db := client.Database("vendora_test")
	testColl = mongox.NewCollection[inMongo.ProductDocument](db.Collection("products"))
	testRepo = inMongo.NewProductRepo(testColl)

	code := m.Run()

	if err := testcontainers.TerminateContainer(mongoContainer); err != nil {
		log.Printf("failed to terminate container: %v", err)
	}
	_ = client.Disconnect(ctx)
	os.Exit(code)
}
