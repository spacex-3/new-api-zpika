package model

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"
)

type LogChannelOption struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// Resolve names separately because logs can live on another database.
func LogChannelSuggestions(ctx context.Context, task bool, start, end int64) ([]LogChannelOption, error) {
	if start <= 0 || end < start {
		return nil, errors.New("invalid log interval")
	}
	query := LOG_DB.WithContext(ctx).Model(&Log{})
	ts := "created_at"
	if task {
		query = DB.WithContext(ctx).Model(&Task{})
		ts = "submit_time"
	}
	var ids []int
	if err := query.Where(ts+" BETWEEN ? AND ?", start, end).Where("channel_id > 0").Group("channel_id").Order("MAX("+ts+") DESC, channel_id ASC").Pluck("channel_id", &ids).Error; err != nil {
		return nil, err
	}
	names := map[int]string{}
	for i := 0; i < len(ids); i += 500 {
		var rows []LogChannelOption
		if err := DB.WithContext(ctx).Model(&Channel{}).Select("id", "name").Where("id IN ?", ids[i:min(i+500, len(ids))]).Scan(&rows).Error; err != nil {
			return nil, err
		}
		for _, r := range rows {
			names[r.ID] = r.Name
		}
	}
	options := make([]LogChannelOption, 0, len(ids))
	for _, id := range ids {
		options = append(options, LogChannelOption{ID: id, Name: names[id]})
	}
	return options, nil
}

func taskTokenID(db *gorm.DB) string {
	switch db.Dialector.Name() {
	case "postgres":
		return "CAST(private_data->>'token_id' AS bigint)"
	case "mysql":
		return "CAST(JSON_UNQUOTE(JSON_EXTRACT(private_data, '$.token_id')) AS UNSIGNED)"
	default:
		return "json_extract(private_data, '$.token_id')"
	}
}

func filterTaskNames(query *gorm.DB, params SyncTaskQueryParams) *gorm.DB {
	if params.ModelName != "" {
		column := taskRequestModelColumn(query)
		if query.Dialector.Name() == "mysql" {
			column = "BINARY " + column
		}
		query = query.Where(column+" = ?", params.ModelName)
	}
	if params.Username != "" {
		query = query.Where("user_id IN (?)", DB.Model(&User{}).Select("id").Where("username = ?", params.Username))
	}
	if params.TokenName != "" {
		query = query.Where("(user_id, "+taskTokenID(query)+") IN (?)", DB.Unscoped().Model(&Token{}).Select("user_id,id").Where("name = ?", params.TokenName))
	}
	return query
}

// LogSuggestions returns the most recently used distinct names in the requested interval.
// A positive owner restricts the query to the personal log view.
func LogSuggestions(ctx context.Context, task bool, owner int, field, term string, start, end int64) ([]string, error) {
	if owner < 0 || start <= 0 || end < start || (owner != 0 && (field == "username" || task)) {
		return nil, errors.New("invalid log scope")
	}
	query := LOG_DB.WithContext(ctx).Model(&Log{})
	column := field
	timestamp := "created_at"
	switch field {
	case "model_name", "username", "token_name":
	default:
		return nil, errors.New("invalid log field")
	}
	if task {
		query = DB.WithContext(ctx).Model(&Task{})
		timestamp = "submit_time"
		switch field {
		case "username":
			query = query.Joins("JOIN (?) AS owners ON owners.id = user_id", DB.Model(&User{}).Select("id, username"))
			column = "owners.username"
		case "token_name":
			query = query.Joins("JOIN (?) AS keys_used ON keys_used.id = "+taskTokenID(query)+" AND keys_used.owner_id = user_id", DB.Unscoped().Model(&Token{}).Select("id, user_id AS owner_id, name"))
			column = "keys_used.name"
		case "model_name":
			column = taskRequestModelColumn(query)
		}
	} else if owner > 0 {
		query = query.Where("user_id = ?", owner)
	}
	query = query.Where(timestamp+" BETWEEN ? AND ?", start, end).Where(column + " <> ''")
	if term != "" {
		escaped := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(term)
		if query.Dialector.Name() == "clickhouse" {
			query = query.Where("positionCaseInsensitiveUTF8("+column+", ?) > 0", term)
		} else {
			query = query.Where("LOWER("+column+") LIKE LOWER(?) ESCAPE '!'", "%"+escaped+"%")
		}
	}
	names := []string{}
	err := query.Select(column + " AS suggestion").Group("suggestion").Order("MAX(" + timestamp + ") DESC, suggestion ASC").Limit(100).Scan(&names).Error
	return names, err
}
