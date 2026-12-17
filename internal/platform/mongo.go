package platform

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const MongoQueryTimeout time.Duration = 3 * time.Second

func NewMongoConn(addr string) (*mongo.Client, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
	defer cancel()
	client, err := mongo.Connect(options.Client().ApplyURI(addr))
	if err != nil {
		return nil, err
	}
	if err := client.Ping(ctx, nil); err != nil {
		discCtx, discCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer discCancel()
		_ = client.Disconnect(discCtx)
		return nil, err
	}
	return client, nil
}

// ConnToCollection returns a mongoDB collection.
//
// Make sure it has the right databaseName and collectionName parameters.
func ConnToCollection(client *mongo.Client, databaseName, collectionName string) *mongo.Collection {
	return client.Database(databaseName).Collection(collectionName)
}

func EnsureProductIndexes(ctx context.Context, mongoColl *mongo.Collection) error {
	opCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	models := []mongo.IndexModel{
		{
			Keys: bson.D{{Key: "name", Value: 1}},
			Options: options.Index().
				SetName("idx_products_name"),
		},
		{
			Keys: bson.D{
				{Key: "created_at", Value: -1},
				{Key: "_id", Value: 1},
			},
			Options: options.Index().
				SetName("idx_products_created_at_id"),
		},
	}
	_, err := mongoColl.Indexes().CreateMany(opCtx, models)
	return err
}
