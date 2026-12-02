package main

import (
	"errors"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type EventSpec struct {
	ID     string   `json:"id"`
	Label  string   `json:"label"`
	Source string   `json:"source"`
	Fields []string `json:"fields"`
	Note   string   `json:"note"`
}

var catalog = []EventSpec{
	{"recharge.received", "Recharge received", "topups", []string{"customer_id", "customer_name", "email", "order_id", "source", "amount_rmb", "balance_added", "remaining_balance", "today_total_rmb", "customer_today_rmb", "customer_total_rmb"}, "Observed after payment completion; RMB totals cover Epay and administrator credits. Balances are observed values."},
	{"balance.adjusted", "Administrator balance adjustment", "audit", []string{"customer_id", "customer_name", "actor_id", "actor_name", "before", "after", "change", "action"}, "Uses successful audit records. Balance changes are not automatically refunds or cash income."},
	{"channel.errors", "Frequent channel errors", "errors", []string{"channel_id", "channel_name", "error_code", "http_status", "count"}, "Counts recorded errors in a rolling window; successful requests do not reset the count. Error logging must be enabled."},
	{"channel.disabled", "Channel automatically disabled", "channels", []string{"channel_id", "channel_name", "before", "after"}, "Compares observed states; short changes between polls may not be visible."},
	{"channel.restored", "Channel automatically restored", "channels", []string{"channel_id", "channel_name", "before", "after"}, "Reports an observed transition from automatic disable to enabled."},
	{"user.created", "User registered or created", "users", []string{"customer_id", "customer_name", "email", "role", "status"}, "New user records include site registration and administrator creation; the source cannot always be distinguished."},
	{"user.changed", "User status, role or deletion changed", "users", []string{"customer_id", "customer_name", "email", "before", "after", "changed_fields", "role", "status"}, "Compares observed status, role and deletion fields; rapid intermediate changes may not be visible."},
	{"redemption.used", "Redemption code used", "redemptions", []string{"customer_id", "redemption_id", "name", "balance_added"}, "Reads redemption status; never reads or sends the redeemable code."},
	{"subscription.purchased", "Subscription purchased", "orders", []string{"customer_id", "order_id", "plan_id", "source", "order_amount"}, "Successful subscription orders; order amount retains the provider currency and is not assumed to be RMB."},
	{"subscription.renewed", "Subscription expiry extended", "subscriptions", []string{"customer_id", "subscription_id", "plan_id", "before", "after", "expires_at"}, "An extension of an existing subscription. A newly purchased instance remains a purchase event."},
	{"subscription.expired", "Subscription expired", "subscriptions", []string{"customer_id", "subscription_id", "plan_id", "expires_at"}, "Observed end time reached or status became expired; does not modify the subscription."},
	{"channel.changed", "Channel created, modified or deleted", "audit", []string{"channel_id", "channel_name", "actor_id", "actor_name", "action", "changed_fields"}, "Uses successful management audits; only available field names are shown, never credentials or upstream addresses."},
	{"settings.changed", "System setting changed", "audit", []string{"setting_key", "actor_id", "actor_name"}, "Reports setting names from successful audit records; setting values are never included."},
	{"balance.low", "Selected user balance below threshold", "balances", []string{"customer_id", "customer_name", "email", "before", "after", "remaining_balance"}, "Select explicit user IDs. Alerts on an observed downward crossing, and rearms after recovery. Amounts use wallet USD units."},
}

type Condition struct {
	Field string `json:"field"`
	Op    string `json:"op"`
	Value string `json:"value"`
}
type Rule struct {
	ID         string      `json:"id"`
	Name       string      `json:"name"`
	Enabled    bool        `json:"enabled"`
	Event      string      `json:"event"`
	Target     string      `json:"target"`
	EntityIDs  []int64     `json:"entity_ids"`
	Conditions []Condition `json:"conditions"`
	Title      string      `json:"title"`
	Body       string      `json:"body"`
	Cooldown   int64       `json:"cooldown"`
	Window     int64       `json:"window"`
	Threshold  float64     `json:"threshold"`
	Since      int64       `json:"since"`
}
type Event struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Entity string `json:"entity"`
	At     int64  `json:"at"`
	Fields Row    `json:"fields"`
}

var placeholder = regexp.MustCompile(`\{\{([a-z][a-z0-9_]*)\}\}`)
var identifier = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

func specFor(id string) (EventSpec, bool) {
	for _, s := range catalog {
		if s.ID == id {
			return s, true
		}
	}
	return EventSpec{}, false
}
func fieldsFor(spec EventSpec) []string {
	return append([]string{"event", "entity_id", "occurred_at", "observed_at"}, spec.Fields...)
}
func validateTemplate(value string, spec EventSpec, limit int) error {
	if len(value) > limit || strings.ContainsRune(value, '\x00') {
		return errors.New("Notification template is too long or invalid")
	}
	valid := true
	rest := placeholder.ReplaceAllStringFunc(value, func(match string) string {
		if !slices.Contains(fieldsFor(spec), match[2:len(match)-2]) {
			valid = false
		}
		return ""
	})
	if !valid || strings.Contains(rest, "{{") || strings.Contains(rest, "}}") {
		return errors.New("Unknown or invalid Bark template field")
	}
	return nil
}
func validateRules(rules []Rule, targets map[string]Target) error {
	if len(rules) > 50 {
		return errors.New("At most 50 notification rules are allowed")
	}
	seen := map[string]bool{}
	for _, r := range rules {
		spec, ok := specFor(r.Event)
		if !ok || !identifier.MatchString(r.ID) || r.ID == "test" || seen[r.ID] || strings.TrimSpace(r.Name) == "" || len(r.Name) > 200 {
			return errors.New("Invalid notification rule")
		}
		seen[r.ID] = true
		if _, ok := targets[r.Target]; !ok {
			return errors.New("Unknown notification recipient")
		}
		if r.Cooldown < 0 || r.Cooldown > 86400 || r.Window < 10 || r.Window > 3600 || r.Threshold < 0 || math.IsNaN(r.Threshold) || math.IsInf(r.Threshold, 0) {
			return errors.New("Invalid notification threshold or interval")
		}
		if r.Event == "channel.errors" && (r.Threshold < 1 || r.Threshold > 1000 || math.Trunc(r.Threshold) != r.Threshold) {
			return errors.New("Error threshold must be an integer from 1 to 1000")
		}
		if len(r.EntityIDs) > 100 || (r.Event == "balance.low" && len(r.EntityIDs) == 0) {
			return errors.New("Select up to 100 user or channel IDs")
		}
		for _, id := range r.EntityIDs {
			if id <= 0 {
				return errors.New("Entity IDs must be positive integers")
			}
		}
		if err := validateTemplate(r.Title, spec, 512); err != nil {
			return err
		}
		if err := validateTemplate(r.Body, spec, 8192); err != nil {
			return err
		}
		if len(r.Conditions) > 8 {
			return errors.New("At most eight conditions are allowed")
		}
		for _, c := range r.Conditions {
			if !slices.Contains(fieldsFor(spec), c.Field) || !slices.Contains([]string{"eq", "ne", "contains", "gte", "lte"}, c.Op) || len(c.Value) > 256 {
				return errors.New("Invalid notification condition")
			}
			if c.Op == "gte" || c.Op == "lte" {
				n, err := strconv.ParseFloat(c.Value, 64)
				if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
					return errors.New("Numeric conditions require a finite number")
				}
			}
		}
	}
	return nil
}
func matches(r Rule, e Event) bool {
	if !r.Enabled || r.Event != e.Kind || e.At < r.Since {
		return false
	}
	if len(r.EntityIDs) > 0 && !slices.Contains(r.EntityIDs, integer(e.Entity)) {
		return false
	}
	for _, c := range r.Conditions {
		value, ok := e.Fields[c.Field]
		if !ok {
			return false
		}
		switch c.Op {
		case "eq":
			if value != c.Value {
				return false
			}
		case "ne":
			if value == c.Value {
				return false
			}
		case "contains":
			if !strings.Contains(value, c.Value) {
				return false
			}
		case "gte", "lte":
			n, err := strconv.ParseFloat(value, 64)
			if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
				return false
			}
			if c.Op == "gte" && n < number(c.Value) || c.Op == "lte" && n > number(c.Value) {
				return false
			}
		}
	}
	return true
}
func renderTemplate(value, fallback string, fields Row) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	result := placeholder.ReplaceAllStringFunc(value, func(match string) string {
		if v, ok := fields[match[2:len(match)-2]]; ok {
			return v
		}
		return "-"
	})
	if strings.TrimSpace(result) == "" {
		return fallback
	}
	return result
}
