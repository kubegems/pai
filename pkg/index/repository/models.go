// Copyright (C) 2023 The Kubegems Authors
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published
// by the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

package repository

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"k8s.io/utils/pointer"
	"kubegems.io/kubegems/pkg/utils/httputil/response"
)

const (
	AnnotationRequieToken = "modelx.kubegems.io/token-required"
	KindModel             = "models"
	KindDataset           = "datasets"
)

type ModelsRepository struct {
	db          *mongo.Database
	Collections map[string]*mongo.Collection
}

func NewModelsRepository(db *mongo.Database) *ModelsRepository {
	return &ModelsRepository{
		db: db,
		Collections: map[string]*mongo.Collection{
			KindModel:   db.Collection(KindModel),
			KindDataset: db.Collection(KindDataset),
		},
	}
}

func (m *ModelsRepository) CollectionOf(source string) *mongo.Collection {
	if col, ok := m.Collections[source]; !ok {
		newCol := m.db.Collection(source)
		m.Collections[source] = newCol
		return newCol
	} else {
		return col
	}
}

func (m *ModelsRepository) InitSchema(ctx context.Context) error {
	for _, c := range m.Collections {
		if _, err := c.Indexes().CreateMany(ctx, []mongo.IndexModel{
			{
				Keys: bson.D{
					{Key: "source", Value: 1},
					{Key: "name", Value: 1},
				},
				Options: &options.IndexOptions{
					Unique: pointer.Bool(true),
				},
			},
			// we used this uniq index at list models page
			{Keys: bson.D{
				{Key: "recomment", Value: -1},
				{Key: "downloads", Value: -1},
				{Key: "name", Value: 1},
				{Key: "task", Value: 1},
			}},
		}); err != nil {
			return err
		}
	}
	return nil
}

type ModelListOptions struct {
	CommonListOptions
	Source       string
	Tags         []string
	License      string
	Framework    string
	Task         string
	Recomment    bool
	WithRating   bool
	WithDisabled bool
	WithVersions bool
}

func (o *ModelListOptions) ToConditionAndFindOptions() (interface{}, *options.FindOptions) {
	cond := bson.M{}
	if o.Source != "" {
		cond["source"] = o.Source
	}
	if o.Search != "" {
		cond["name"] = bson.M{"$regex": o.Search}
	}
	if len(o.Tags) != 0 {
		cond["tags"] = bson.M{"$all": o.Tags}
	}
	if o.Framework != "" {
		cond["framework"] = o.Framework
	}
	if o.License != "" {
		cond["license"] = o.License
	}
	if o.Task != "" {
		cond["task"] = o.Task
	}
	if !o.WithDisabled {
		cond["enabled"] = true
	}
	if o.Recomment {
		cond["recomment"] = bson.M{"$gt": 0}
	}
	sort := bson.D{}

	if o.Sort != "" {
		for _, item := range strings.Split(o.Sort, ",") {
			if item == "" {
				continue
			}
			if item[0] == '-' {
				sort = append(sort, bson.E{Key: item[1:], Value: -1})
			} else {
				sort = append(sort, bson.E{Key: item, Value: 1})
			}
		}
	} else {
		// 默认排序以 推荐值 降序，名称升序
		sort = append(sort, bson.E{Key: "recomment", Value: -1})
		sort = append(sort, bson.E{Key: "downloads", Value: -1})
		sort = append(sort, bson.E{Key: "name", Value: 1})
	}

	if o.Page <= 0 {
		o.Page = 1
	}
	if o.Size <= 0 {
		o.Size = 10
	}
	return cond, options.Find().SetSort(sort).SetLimit(int64(o.Size)).SetSkip(int64((o.Page - 1) * o.Size))
}

type ModelWithAddtional struct {
	Model  `bson:",inline" json:",inline"`
	Rating *Rating `bson:"rating" json:"rating"`
}

func (m *ModelsRepository) Get(ctx context.Context, source, kind, name string,
	includedisabled bool,
) (ModelWithAddtional, error) {
	cond := bson.M{"source": source, "name": name}
	if !includedisabled {
		cond["enabled"] = true
	}

	ret := ModelWithAddtional{}
	if err := m.CollectionOf(kind).FindOne(ctx, cond).Decode(&ret); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return ret, response.NewStatusErrorMessage(http.StatusNotFound, fmt.Sprintf("model %s not found", name))
		}
		return ModelWithAddtional{}, err
	}
	return ret, nil
}

func (m *ModelsRepository) Count(ctx context.Context, kind string, opts ModelListOptions) (int64, error) {
	cond, _ := opts.ToConditionAndFindOptions()
	return m.CollectionOf(kind).CountDocuments(ctx, cond)
}

// nolint: funlen
func (m *ModelsRepository) List(ctx context.Context, kind string, opts ModelListOptions) ([]ModelWithAddtional, error) {
	cond, findoptions := opts.ToConditionAndFindOptions()
	showfields := bson.M{
		"_id":              0,
		"source":           1,
		"name":             1,
		"rating":           1,
		"framework":        1,
		"likes":            1,
		"task":             1,
		"recomment":        1,
		"recommentcontent": 1,
		"downloads":        1,
		"tags":             1,
		"created_at":       1,
		"updated_at":       1,
		"lastModified":     1,
		"enabled":          1,
		"annotations":      1,
	}

	pipline := []bson.M{
		{"$match": cond},
		{"$sort": findoptions.Sort},
		{"$skip": findoptions.Skip},
		{"$limit": findoptions.Limit},
	}
	if opts.WithRating {
		pipline = append(pipline,
			bson.M{
				"$lookup": bson.M{
					"from": "comments",
					"let":  bson.M{"postid": PostIDConcat(kind)},
					"pipeline": []bson.M{
						{"$match": bson.M{
							"$expr":  bson.M{"$eq": []string{"$postid", "$$postid"}},
							"rating": bson.M{"$gt": 0},
						}},
						{"$group": bson.M{
							"_id":    "$postid",
							"rating": bson.M{"$avg": "$rating"},
							"count":  bson.M{"$sum": 1},
							"total":  bson.M{"$sum": "$rating"},
						}},
					},
					"as": "rating",
				},
			},
			bson.M{
				"$set": bson.M{"rating": bson.M{"$arrayElemAt": bson.A{"$rating", 0}}},
			},
		)
		showfields["rating"] = 1
	}
	if opts.WithVersions {
		// set default versions, cause we do not have any other version
		pipline = append(pipline, bson.M{
			"$set": bson.M{"versions": bson.A{"latest"}},
		})
		showfields["versions"] = 1
	}
	if opts.WithDisabled {
		showfields["enabled"] = 1
	}

	pipline = append(pipline, bson.M{"$project": showfields})
	cursor, err := m.CollectionOf(kind).Aggregate(ctx, pipline)
	if err != nil {
		return nil, err
	}
	into := []ModelWithAddtional{}
	if err = cursor.All(ctx, &into); err != nil {
		return nil, err
	}
	return into, nil
}

func (m *ModelsRepository) Create(ctx context.Context, kind string, model Model) error {
	_, err := m.CollectionOf(kind).InsertOne(ctx, model)
	return err
}

func (m *ModelsRepository) Update(ctx context.Context, kind string, model *Model) error {
	result := m.CollectionOf(kind).FindOneAndUpdate(ctx,
		bson.M{
			"source": model.Source,
			"name":   model.Name,
		},
		bson.M{
			"$set": bson.M{
				"recomment":        model.Recomment,
				"recommentcontent": model.RecommentContent,
				"tags":             model.Tags,
				"enabled":          model.Enabled,
				"annotations":      model.Annotations,
			},
		},
	)
	if err := result.Err(); err != nil {
		return err
	}
	_ = result.Decode(model)
	return nil
}

func (m *ModelsRepository) CreateOrUpdateFromSync(ctx context.Context, kind string, model *Model) error {
	now := time.Now()
	_, err := m.CollectionOf(kind).UpdateOne(ctx,
		bson.M{"source": model.Source, "name": model.Name},
		bson.M{
			"$set": bson.M{
				"versions":     model.Versions,
				"lastModified": model.LastModified,
				"tags":         model.Tags,
				"framework":    model.Framework,
				"downloads":    model.Downloads,
				"likes":        model.Likes,
				"paper":        model.Paper,
				"task":         model.Task,
				"license":      model.License,
				"author":       model.Author,
			},
			"$setOnInsert": bson.M{
				"created_at":       now,
				"updated_at":       now,
				"enabled":          true,
				"recommend":        model.Recomment,
				"recommentcontent": model.RecommentContent,
				"annotations":      model.Annotations,
			},
		},
		options.Update().SetUpsert(true),
	)
	if err != nil {
		// when upsert, we will get ErrNoDocuments
		if err == mongo.ErrNoDocuments {
			return nil
		}
		return err
	}
	return nil
}

func (m *ModelsRepository) Delete(ctx context.Context, source, kind, name string) error {
	_, err := m.CollectionOf(kind).DeleteOne(ctx, bson.M{"source": source, "name": name})
	return err
}

type Selectors struct {
	Tags       []string `json:"tags"`
	Frameworks []string `json:"frameworks"`
	Licenses   []string `json:"licenses"`
	Tasks      []string `json:"tasks"`
}

func (m *ModelsRepository) ListSelectors(
	ctx context.Context, kind string, listopts ModelListOptions,
) (*Selectors, error) {
	cond, _ := listopts.ToConditionAndFindOptions()
	collection := m.CollectionOf(kind)
	distincttags, _ := collection.Distinct(ctx, "tags", cond)
	distinctframeworks, _ := collection.Distinct(ctx, "framework", cond)
	distinctlicenses, _ := collection.Distinct(ctx, "license", cond)
	distincttasks, _ := collection.Distinct(ctx, "task", cond)

	tostrings := func(data []interface{}) []string {
		ret := make([]string, 0, len(data))
		for _, item := range data {
			if val, ok := item.(string); ok && val != "" {
				ret = append(ret, val)
			}
		}
		return ret
	}
	selectors := &Selectors{
		Tags:       tostrings(distincttags),
		Frameworks: tostrings(distinctframeworks),
		Licenses:   tostrings(distinctlicenses),
		Tasks:      tostrings(distincttasks),
	}
	return selectors, nil
}

func (r *ModelsRepository) ListVersions(ctx context.Context, source, kind, model string) ([]ModelVersion, error) {
	cond := bson.M{
		"source": source,
		"name":   model,
	}
	opts := &options.FindOneOptions{
		Projection: bson.M{"versions": 1}, // only return versions
	}
	modelWithVersion := &Model{}
	if err := r.CollectionOf(kind).FindOne(ctx, cond, opts).Decode(modelWithVersion); err != nil {
		if err == mongo.ErrNoDocuments {
			return nil, fmt.Errorf("model %s/%s not found", source, model)
		}
		return nil, err
	}
	return modelWithVersion.Versions, nil
}

func (r *ModelsRepository) GetVersion(ctx context.Context, source, kind, model, version string) (ModelVersion, error) {
	versions, err := r.ListVersions(ctx, source, kind, model)
	if err != nil {
		return ModelVersion{}, err
	}
	for _, v := range versions {
		if v.Name == version {
			return v, nil
		}
	}
	return ModelVersion{}, fmt.Errorf("version %s not found", version)
}
