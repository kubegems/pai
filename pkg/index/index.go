package index

import (
	"context"
	"fmt"
	"strings"

	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"kubegems.io/pai/pkg/index/api"
)

func NewAPI(ctx context.Context, mongoOptions *MongoOptions) (*api.ModelsAPI, error) {
	mongocli, err := NewMongo(ctx, mongoOptions)
	if err != nil {
		return nil, fmt.Errorf("new mongo: %v", err)
	}
	db := mongocli.Database(mongoOptions.Database)
	// setup api
	modelsapi, err := api.NewModelsAPI(ctx, db)
	if err != nil {
		return nil, fmt.Errorf("setup models api: %v", err)
	}
	return modelsapi, nil
}

type MongoOptions struct {
	Addr     string `json:"addr,omitempty" description:"mongodb address"`
	Database string `json:"database,omitempty" description:"mongodb database"`
	Username string `json:"username,omitempty" description:"mongodb username"`
	Password string `json:"password,omitempty" description:"mongodb password"`
}

func NewMongo(ctx context.Context, opt *MongoOptions) (*mongo.Client, error) {
	mongoopt := &options.ClientOptions{
		Hosts: strings.Split(opt.Addr, ","),
	}
	if opt.Username != "" && opt.Password != "" {
		mongoopt.Auth = &options.Credential{
			Username: opt.Username,
			Password: opt.Password,
		}
	}
	mongocli, err := mongo.NewClient(mongoopt)
	if err != nil {
		return nil, fmt.Errorf("new mongo client: %v", err)
	}
	if err := mongocli.Connect(ctx); err != nil {
		return nil, fmt.Errorf("connect mongo: %v", err)
	}
	return mongocli, nil
}
