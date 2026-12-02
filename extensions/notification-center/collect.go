package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

const snapshotLimit = 10000
const batchSize = 200

func newEvent(id, kind, entity string, at int64, fields Row, now time.Time) Event {
	if at <= 0 {
		at = now.Unix()
	}
	zone := time.FixedZone("Beijing", 8*3600)
	fields["event"] = kind
	fields["entity_id"] = entity
	fields["occurred_at"] = time.Unix(at, 0).In(zone).Format("2006-01-02 15:04:05")
	fields["observed_at"] = now.In(zone).Format("2006-01-02 15:04:05")
	return Event{ID: id, Kind: kind, Entity: entity, At: at, Fields: fields}
}

func (e *Engine) collect(ctx context.Context, s *State, source string, now time.Time) (int, error) {
	switch source {
	case "audit", "errors":
		return e.collectLogs(ctx, s, source, now)
	case "topups", "orders":
		return e.collectOrders(ctx, s, source, now)
	default:
		return e.collectSnapshots(ctx, s, source, now)
	}
}

func (e *Engine) collectOrders(ctx context.Context, s *State, source string, now time.Time) (int, error) {
	table, columns := "top_ups", "id,user_id,amount,money,payment_provider,payment_method,complete_time,status"
	if source == "orders" {
		table, columns = "subscription_orders", "id,user_id,plan_id,money,payment_provider,complete_time,status"
	}
	cursor, initialized := s.Cursors[source]
	if !initialized {
		rows, err := e.main.selectRows(ctx, "SELECT COALESCE(MAX(id),0) AS id FROM "+table)
		if err != nil {
			return 0, err
		}
		cursor = Cursor{ID: integer(rows[0]["id"]), BaselineID: integer(rows[0]["id"]), Seen: map[string]bool{}, Pending: map[string]Row{}}
		pending, err := e.main.selectRows(ctx, "SELECT "+columns+" FROM "+table+" WHERE status = ? ORDER BY id LIMIT 10001", "pending")
		if err != nil {
			return 0, err
		}
		if len(pending) > snapshotLimit {
			return 0, errors.New("pending order limit exceeded; source paused")
		}
		for _, row := range pending {
			cursor.Pending[row["id"]] = row
		}
		s.Cursors[source] = cursor
		return len(pending), nil
	}
	rows, err := e.main.selectRows(ctx, "SELECT "+columns+" FROM "+table+" WHERE id > ? ORDER BY id LIMIT 200", cursor.ID)
	if err != nil {
		return 0, err
	}
	// Revisit previously pending orders by primary key. A payment callback may
	// complete a much older order; advancing an insertion cursor cannot lose it.
	ids := make([]string, 0, len(cursor.Pending))
	for id := range cursor.Pending {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, func(a, b string) int {
		if integer(a) < integer(b) {
			return -1
		}
		if a == b {
			return 0
		}
		return 1
	})
	// Rotate pending checks using a persisted checkpoint, rather than starving
	// later pending IDs behind abandoned early orders.
	checkKey := source + "_pending"
	checkpoint := s.Cursors[checkKey].ID
	start := slices.IndexFunc(ids, func(id string) bool { return integer(id) > checkpoint })
	if start < 0 {
		start = 0
	}
	end := min(start+batchSize, len(ids))
	if end > start {
		args := make([]any, 0, end-start)
		marks := make([]string, 0, end-start)
		for _, id := range ids[start:end] {
			args = append(args, integer(id))
			marks = append(marks, "?")
		}
		pending, err := e.main.selectRows(ctx, "SELECT "+columns+" FROM "+table+" WHERE id IN ("+strings.Join(marks, ",")+") ORDER BY id", args...)
		if err != nil {
			return 0, err
		}
		rows = append(rows, pending...)
		s.Cursors[checkKey] = Cursor{ID: integer(ids[end-1])}
		found := map[string]bool{}
		for _, row := range pending {
			found[row["id"]] = true
		}
		for _, id := range ids[start:end] {
			if !found[id] {
				delete(cursor.Pending, id)
			}
		}
	}
	// Small replay overlap tolerates rows whose lower IDs committed late.
	replay, err := e.main.selectRows(ctx, "SELECT "+columns+" FROM "+table+" WHERE id > ? AND id <= ? ORDER BY id LIMIT 200", max(int64(0), cursor.ID-200), cursor.ID)
	if err != nil {
		return 0, err
	}
	rows = append(rows, replay...)
	userCache := map[string]Row{}
	if source == "topups" {
		ids := map[int64]bool{}
		for _, row := range rows {
			_, pending := cursor.Pending[row["id"]]
			if row["status"] == "success" && !cursor.Seen[row["id"]] && (integer(row["id"]) > cursor.BaselineID || pending) {
				ids[integer(row["user_id"])] = true
			}
		}
		if len(ids) > 0 {
			args := []any{}
			marks := []string{}
			for id := range ids {
				args = append(args, id)
				marks = append(marks, "?")
			}
			users, err := e.main.selectRows(ctx, "SELECT id,username,display_name,email,quota FROM users WHERE id IN ("+strings.Join(marks, ",")+")", args...)
			if err != nil {
				return 0, err
			}
			for _, user := range users {
				userCache[user["id"]] = user
			}
		}
	}
	for _, row := range rows {
		id := row["id"]
		cursor.ID = max(cursor.ID, integer(id))
		if row["status"] == "pending" {
			cursor.Pending[id] = row
			continue
		}
		_, wasPending := cursor.Pending[id]
		delete(cursor.Pending, id)
		if integer(id) <= cursor.BaselineID && !wasPending {
			continue
		}
		if row["status"] != "success" || cursor.Seen[id] {
			continue
		}
		cursor.Seen[id] = true
		// Initial replay must not notify historical successful orders.
		if integer(row["complete_time"]) < earliestRuleTime(s.Rules, source) {
			continue
		}
		fields := Row{"customer_id": row["user_id"], "order_id": id, "source": row["payment_provider"]}
		kind := "subscription.purchased"
		if source == "topups" {
			if integer(row["amount"]) <= 0 {
				continue
			}
			kind = "recharge.received"
			fields["amount_rmb"] = "-"
			if row["payment_provider"] == "epay" || row["payment_provider"] == "admin" {
				fields["amount_rmb"] = fmt.Sprintf("%.2f", number(row["money"]))
			}
			switch row["payment_provider"] {
			case "admin", "creem":
				fields["balance_added"] = balance(row["amount"])
			case "stripe":
				fields["balance_added"] = row["money"]
			default:
				fields["balance_added"] = row["amount"]
			}
			if user, found := userCache[row["user_id"]]; found {
				fields["customer_name"] = user["display_name"]
				if fields["customer_name"] == "" {
					fields["customer_name"] = user["username"]
				}
				fields["email"] = user["email"]
				fields["remaining_balance"] = balance(user["quota"])
			}
		} else {
			fields["plan_id"] = row["plan_id"]
			fields["order_amount"] = row["money"]
		}
		s.Pending = append(s.Pending, newEvent(source+":"+id, kind, row["user_id"], integer(row["complete_time"]), fields, now))
	}
	if len(cursor.Pending) > snapshotLimit {
		return 0, errors.New("pending order limit exceeded; source paused")
	}
	for id := range cursor.Seen {
		if integer(id) < cursor.ID-200 {
			delete(cursor.Seen, id)
		}
	}
	s.Cursors[source] = cursor
	return len(rows), nil
}
func earliestRuleTime(rules []Rule, source string) int64 {
	since := int64(1 << 62)
	for _, r := range rules {
		spec, ok := specFor(r.Event)
		if r.Enabled && ok && spec.Source == source {
			since = min(since, r.Since)
		}
	}
	return since
}

func (e *Engine) collectLogs(ctx context.Context, s *State, source string, now time.Time) (int, error) {
	table, columns, filter := "audit_logs", "id,event_id,user_id,username,created_at,action,success,other", ""
	if source == "errors" {
		table, columns, filter = "logs", "id,created_at,channel,other", " AND type = 5"
	}
	cursor, initialized := s.Cursors[source]
	if !initialized {
		rows, err := e.logs.selectRows(ctx, "SELECT COALESCE(MAX(id),0) AS id FROM "+table)
		if err != nil {
			return 0, err
		}
		s.Cursors[source] = Cursor{ID: integer(rows[0]["id"]), BaselineID: integer(rows[0]["id"]), Seen: map[string]bool{}}
		return 0, nil
	}
	high, err := e.logs.selectRows(ctx, "SELECT COALESCE(MAX(id),0) AS id FROM "+table)
	if err != nil {
		return 0, err
	}
	rows, err := e.logs.selectRows(ctx, "SELECT "+columns+" FROM "+table+" WHERE id > ? AND id <= ?"+filter+" ORDER BY id LIMIT 200", cursor.ID, integer(high[0]["id"]))
	if err != nil {
		return 0, err
	}
	caughtUp := len(rows) < batchSize
	replay, err := e.logs.selectRows(ctx, "SELECT "+columns+" FROM "+table+" WHERE id > ? AND id <= ?"+filter+" ORDER BY id LIMIT 200", max(int64(0), cursor.ID-200), cursor.ID)
	if err != nil {
		return 0, err
	}
	rows = append(rows, replay...)
	channelCache := map[string]string{}
	if source == "errors" {
		ids := map[int64]bool{}
		for _, row := range rows {
			if integer(row["id"]) > cursor.BaselineID && !cursor.Seen[row["id"]] && integer(row["channel"]) > 0 {
				ids[integer(row["channel"])] = true
			}
		}
		if len(ids) > 0 {
			args := []any{}
			marks := []string{}
			for id := range ids {
				args = append(args, id)
				marks = append(marks, "?")
			}
			channels, err := e.main.selectRows(ctx, "SELECT id,name FROM channels WHERE id IN ("+strings.Join(marks, ",")+")", args...)
			if err != nil {
				return 0, err
			}
			for _, channel := range channels {
				channelCache[channel["id"]] = channel["name"]
			}
		}
	}
	for _, row := range rows {
		id := row["id"]
		cursor.ID = max(cursor.ID, integer(id))
		if integer(id) <= cursor.BaselineID || cursor.Seen[id] {
			continue
		}
		cursor.Seen[id] = true
		if integer(row["created_at"]) < earliestRuleTime(s.Rules, source) {
			continue
		}
		var other struct {
			Op struct {
				Params map[string]json.RawMessage `json:"params"`
			} `json:"op"`
			AdminInfo struct {
				AdminID       int64  `json:"admin_id"`
				AdminUsername string `json:"admin_username"`
				UpstreamError struct {
					ErrorCode  string `json:"error_code"`
					StatusCode int    `json:"status_code"`
				} `json:"upstream_error"`
			} `json:"admin_info"`
			ErrorCode  string `json:"error_code"`
			StatusCode int    `json:"status_code"`
		}
		raw := row["other"]
		if raw == "" {
			raw = "{}"
		}
		if json.Unmarshal([]byte(raw), &other) != nil {
			return 0, errors.New("invalid structured source log; cursor retained")
		}
		if source == "errors" {
			if integer(row["channel"]) <= 0 {
				continue
			}
			code, status := other.ErrorCode, other.StatusCode
			if other.AdminInfo.UpstreamError.ErrorCode != "" {
				code = other.AdminInfo.UpstreamError.ErrorCode
			}
			if other.AdminInfo.UpstreamError.StatusCode != 0 {
				status = other.AdminInfo.UpstreamError.StatusCode
			}
			if !safeErrorCode(code) {
				code = "upstream_error"
			}
			fields := Row{"channel_id": row["channel"], "error_code": code, "http_status": fmt.Sprint(status)}
			fields["channel_name"] = channelCache[row["channel"]]
			s.Pending = append(s.Pending, newEvent("error:"+id, "channel.errors", row["channel"], integer(row["created_at"]), fields, now))
			continue
		}
		if row["success"] != "1" && row["success"] != "true" {
			continue
		}
		// Explicitly project safe keys from structured audit params. Never copy
		// audit payloads, URLs, tokens, request bodies or setting values.
		params := Row{}
		for _, key := range []string{"target_user_id", "target_username", "id", "name", "from", "to", "action", "key", "changed_fields"} {
			var value any
			decoder := json.NewDecoder(strings.NewReader(string(other.Op.Params[key])))
			decoder.UseNumber()
			if decoder.Decode(&value) == nil {
				switch v := value.(type) {
				case string:
					params[key] = v
				case json.Number:
					params[key] = v.String()
				case []any:
					if key == "changed_fields" {
						fields := []string{}
						for _, item := range v {
							if field, ok := item.(string); ok && identifier.MatchString(field) {
								fields = append(fields, field)
							}
						}
						params[key] = strings.Join(fields, ",")
					}
				}
			}
		}
		fields := Row{"actor_id": row["user_id"], "actor_name": row["username"], "action": row["action"]}
		kind, entity := "", ""
		switch row["action"] {
		case "user.quota_add", "user.quota_subtract", "user.quota_override":
			kind, entity = "balance.adjusted", params["target_user_id"]
			fields["customer_id"] = entity
			fields["customer_name"] = params["target_username"]
			fields["before"] = balance(params["from"])
			fields["after"] = balance(params["to"])
			fields["change"] = fmt.Sprintf("%.6f", number(fields["after"])-number(fields["before"]))
		case "option.update":
			kind, entity = "settings.changed", params["key"]
			fields["setting_key"] = entity
		case "channel.create", "channel.update", "channel.delete", "channel.delete_batch", "channel.delete_disabled", "channel.copy", "channel.status_update", "channel.status_update_batch", "channel.tag_edit", "channel.tag_disable", "channel.tag_enable", "channel.tag_batch_set":
			kind, entity = "channel.changed", params["id"]
			fields["channel_id"] = entity
			fields["channel_name"] = params["name"]
			fields["changed_fields"] = params["changed_fields"]
		}
		if kind != "" {
			s.Pending = append(s.Pending, newEvent("audit:"+id, kind, entity, integer(row["created_at"]), fields, now))
		}
	}
	if caughtUp {
		cursor.ID = max(cursor.ID, integer(high[0]["id"]))
	}
	for id := range cursor.Seen {
		if integer(id) < cursor.ID-200 {
			delete(cursor.Seen, id)
		}
	}
	s.Cursors[source] = cursor
	return len(rows), nil
}
func safeErrorCode(code string) bool {
	if code == "" || len(code) > 80 {
		return false
	}
	for _, r := range code {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' || r == '.') {
			return false
		}
	}
	return true
}

func (e *Engine) collectSnapshots(ctx context.Context, s *State, source string, now time.Time) (int, error) {
	query := ""
	args := []any{}
	switch source {
	case "users":
		query = "SELECT id,username,display_name,email,status,role,deleted_at FROM users ORDER BY id LIMIT 10001"
	case "channels":
		query = "SELECT id,name,status FROM channels ORDER BY id LIMIT 10001"
	case "redemptions":
		query = "SELECT id,name,status,quota,used_user_id,redeemed_time FROM redemptions ORDER BY id LIMIT 10001"
	case "subscriptions":
		query = "SELECT id,user_id,plan_id,end_time,status FROM user_subscriptions WHERE status = ? OR end_time >= ? ORDER BY id LIMIT 10001"
		args = []any{"active", now.Unix() - 86400}
	case "balances":
		ids := map[int64]bool{}
		for _, r := range s.Rules {
			if r.Enabled && r.Event == "balance.low" {
				for _, id := range r.EntityIDs {
					ids[id] = true
				}
			}
		}
		if len(ids) > 100 {
			return 0, errors.New("at most 100 distinct balance users can be monitored")
		}
		if len(ids) == 0 {
			return 0, nil
		}
		marks := []string{}
		for id := range ids {
			args = append(args, id)
			marks = append(marks, "?")
		}
		query = "SELECT id,username,display_name,email,quota FROM users WHERE id IN (" + strings.Join(marks, ",") + ") ORDER BY id"
	default:
		return 0, errors.New("unknown read-only source")
	}
	rows, err := e.main.selectRows(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	if len(rows) > snapshotLimit {
		return 0, errors.New("snapshot limit exceeded; no changes inferred from partial data")
	}
	previous, initialized := s.Snapshots[source]
	current := map[string]Row{}
	for _, row := range rows {
		id := row["id"]
		if source == "subscriptions" {
			row["expired"] = "false"
			if row["status"] == "expired" || (integer(row["end_time"]) > 0 && integer(row["end_time"]) <= now.Unix()) {
				row["expired"] = "true"
			}
		}
		current[id] = row
		old, existed := previous[id]
		if !initialized {
			continue
		}
		fields := Row{}
		kind, entity := "", id
		switch source {
		case "users":
			fields = Row{"customer_id": id, "customer_name": row["username"], "email": row["email"], "role": row["role"], "status": row["status"]}
			if !existed && row["deleted_at"] == "" {
				kind = "user.created"
			} else if existed {
				changed := []string{}
				for _, key := range []string{"role", "status", "deleted_at"} {
					if row[key] != old[key] {
						changed = append(changed, key)
					}
				}
				if len(changed) > 0 {
					kind = "user.changed"
					fields["changed_fields"] = strings.Join(changed, ",")
					fields["before"] = old["role"] + "/" + old["status"] + "/" + old["deleted_at"]
					fields["after"] = row["role"] + "/" + row["status"] + "/" + row["deleted_at"]
				}
			}
		case "channels":
			if existed && row["status"] != old["status"] {
				fields = Row{"channel_id": id, "channel_name": row["name"], "before": old["status"], "after": row["status"]}
				if row["status"] == "3" {
					kind = "channel.disabled"
				} else if old["status"] == "3" && row["status"] == "1" {
					kind = "channel.restored"
				}
			}
		case "redemptions":
			if row["status"] == "3" && (!existed || old["status"] != "3") {
				kind, entity = "redemption.used", row["used_user_id"]
				fields = Row{"customer_id": entity, "redemption_id": id, "name": row["name"], "balance_added": balance(row["quota"])}
			}
		case "subscriptions":
			entity = row["user_id"]
			fields = Row{"customer_id": entity, "subscription_id": id, "plan_id": row["plan_id"], "expires_at": row["end_time"], "before": old["end_time"], "after": row["end_time"]}
			if existed && integer(row["end_time"]) > integer(old["end_time"]) {
				kind = "subscription.renewed"
			} else if existed && old["expired"] != "true" && row["expired"] == "true" {
				kind = "subscription.expired"
			}
		case "balances":
			if existed && row["quota"] != old["quota"] {
				kind = "balance.low"
				fields = Row{"customer_id": id, "customer_name": row["username"], "email": row["email"], "before": balance(old["quota"]), "after": balance(row["quota"]), "remaining_balance": balance(row["quota"])}
			}
		}
		if kind != "" {
			encoded, _ := json.Marshal(row)
			s.Pending = append(s.Pending, newEvent(stableID(source, id, string(encoded), textNumber(now.Unix())), kind, entity, now.Unix(), fields, now))
		}
	}
	if initialized && source == "users" {
		for id, old := range previous {
			if _, exists := current[id]; !exists && old["deleted_at"] == "" {
				s.Pending = append(s.Pending, newEvent(stableID("user-delete", id, textNumber(now.Unix())), "user.changed", id, now.Unix(), Row{"customer_id": id, "customer_name": old["username"], "email": old["email"], "changed_fields": "deleted_at", "before": "present", "after": "deleted"}, now))
			}
		}
	}
	s.Snapshots[source] = maps.Clone(current)
	return len(rows), nil
}
