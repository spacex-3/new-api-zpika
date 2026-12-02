package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Engine struct {
	store       *Store
	main        *Source
	logs        *Source
	targets     map[string]Target
	sender      Sender
	interval    time.Duration
	pollOffset  int
	totalsCache map[string]cachedTotals
}

func activeSources(rules []Rule) []string {
	set := map[string]bool{}
	for _, r := range rules {
		if r.Enabled {
			spec, ok := specFor(r.Event)
			if ok {
				set[spec.Source] = true
			}
		}
	}
	result := make([]string, 0, len(set))
	for source := range set {
		result = append(result, source)
	}
	slices.Sort(result)
	return result
}
func (e *Engine) poll(ctx context.Context, now time.Time) error {
	e.store.mu.Lock()
	sources := activeSources(e.store.state.Rules)
	e.store.mu.Unlock()
	if len(sources) == 0 {
		return nil
	}
	offset := e.pollOffset % len(sources)
	for i := range sources {
		source := sources[(offset+i)%len(sources)]
		e.store.mu.Lock()
		if pendingCount(e.store.state) > 400 || len(e.store.state.Pending) >= 10000 {
			e.store.mu.Unlock()
			break
		}
		next := cloneState(e.store.state)
		readCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		count, err := e.collect(readCtx, &next, source, now)
		cancel()
		if len(next.Pending) > 10000 {
			err = errors.New("event queue full; source cursor retained")
		}
		if err != nil {
			next = cloneState(e.store.state)
			status := next.Sources[source]
			status.Error = err.Error()
			next.Sources[source] = status
		} else {
			next.Sources[source] = SourceStatus{LastSuccess: now.Unix(), Rows: count}
		}
		saveErr := e.store.save(next)
		e.store.mu.Unlock()
		e.pollOffset = (offset + i + 1) % len(sources)
		if saveErr != nil {
			return saveErr
		}
	}
	return nil
}

func (e *Engine) process(ctx context.Context, now time.Time) error {
	e.store.mu.Lock()
	defer e.store.mu.Unlock()
	if len(e.store.state.Pending) == 0 {
		return nil
	}
	next := cloneState(e.store.state)
	changed := false
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	processed := 0
	for len(next.Pending) > 0 && pendingCount(next) <= 450 && processed < 200 && ctx.Err() == nil {
		processed++
		event := next.Pending[0]
		totalsLoaded := false
		totals := Row{}
		for _, rule := range next.Rules {
			if !rule.Enabled || rule.Event != event.Kind || event.At < rule.Since {
				continue
			}
			if len(rule.EntityIDs) > 0 && !slices.Contains(rule.EntityIDs, integer(event.Entity)) {
				continue
			}
			candidate := event
			candidate.Fields = Row{}
			for k, v := range event.Fields {
				candidate.Fields[k] = v
			}
			key := rule.ID + ":" + event.Entity
			if rule.Event == "channel.errors" {
				if len(rule.EntityIDs) > 0 && !slices.Contains(rule.EntityIDs, integer(event.Entity)) {
					continue
				}
				// Apply error-code/status conditions before counting, but allow a
				// count condition to be evaluated after the rolling count is known.
				countRule := rule
				countRule.Conditions = nil
				for _, condition := range rule.Conditions {
					if condition.Field != "count" {
						countRule.Conditions = append(countRule.Conditions, condition)
					}
				}
				if !matches(countRule, candidate) {
					continue
				}
				if event.At <= now.Unix()-rule.Window || event.At > now.Unix() {
					continue
				}
				window := next.Windows[key]
				kept := []int64{}
				for _, at := range window {
					if at > now.Unix()-rule.Window && at <= now.Unix() {
						kept = append(kept, at)
					}
				}
				kept = append(kept, event.At)
				slices.Sort(kept)
				if len(kept) > 1000 {
					kept = kept[len(kept)-1000:]
				}
				next.Windows[key] = kept
				candidate.Fields["count"] = strconv.Itoa(len(kept))
				if float64(len(kept)) < rule.Threshold {
					continue
				}
			}
			if rule.Event == "balance.low" && !(number(event.Fields["before"]) >= rule.Threshold && number(event.Fields["after"]) < rule.Threshold) {
				continue
			}
			// Expensive recharge aggregates are evaluated only if a matching
			// rule needs them, on the notification process rather than new-api.
			if rule.Event == "recharge.received" && needsTotals(rule) {
				if !totalsLoaded {
					totalsLoaded = true
					if err := e.rechargeTotals(ctx, &candidate, now); err != nil {
						next.Sources["recharge_totals"] = SourceStatus{Error: err.Error()}
					} else {
						next.Sources["recharge_totals"] = SourceStatus{LastSuccess: now.Unix()}
					}
					for _, field := range []string{"today_total_rmb", "customer_today_rmb", "customer_total_rmb"} {
						value, ok := candidate.Fields[field]
						if !ok {
							value = "-"
						}
						totals[field] = value
					}
				}
				for k, v := range totals {
					candidate.Fields[k] = v
				}
			}
			d := Delivery{ID: stableID(event.ID, rule.ID, rule.Target), RuleID: rule.ID, RuleName: rule.Name, Event: event.Kind, Target: rule.Target, CreatedAt: now.Unix(), NextAt: now.Unix()}
			if !matches(rule, candidate) {
				d.Status = "filtered"
				d.Reason = "Conditions did not match"
				appendDelivery(&next, d)
				continue
			}
			if last := next.Cooldowns[key]; last > 0 && now.Unix()-last < rule.Cooldown {
				d.Status = "suppressed"
				d.Reason = "Cooldown active"
				appendDelivery(&next, d)
				continue
			}
			fallback := event.Kind + " #" + event.Entity
			spec, _ := specFor(event.Kind)
			lines := []string{}
			for _, field := range fieldsFor(spec) {
				if value, ok := candidate.Fields[field]; ok && value != "" {
					lines = append(lines, field+": "+value)
				}
			}
			d.Title = renderTemplate(rule.Title, fallback, candidate.Fields)
			d.Body = renderTemplate(rule.Body, strings.Join(lines, "\n"), candidate.Fields)
			d.Status = "pending"
			appendDelivery(&next, d)
			next.Cooldowns[key] = now.Unix()
		}
		next.Pending = next.Pending[1:]
		changed = true
	}
	for key, at := range next.Cooldowns {
		if now.Unix()-at > 86400 {
			delete(next.Cooldowns, key)
		}
	}
	for key, window := range next.Windows {
		if len(window) == 0 || now.Unix()-window[len(window)-1] > 3600 {
			delete(next.Windows, key)
		}
	}
	if changed {
		return e.store.save(next)
	}
	return nil
}

func needsTotals(r Rule) bool {
	for _, field := range []string{"today_total_rmb", "customer_today_rmb", "customer_total_rmb"} {
		if strings.TrimSpace(r.Body) == "" || strings.Contains(r.Title+r.Body, "{{"+field+"}}") {
			return true
		}
		for _, c := range r.Conditions {
			if c.Field == field {
				return true
			}
		}
	}
	return false
}

type cachedTotals struct {
	At     int64
	Fields Row
}

func (e *Engine) rechargeTotals(ctx context.Context, event *Event, now time.Time) error {
	day := now.In(time.FixedZone("Beijing", 8*3600))
	start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, day.Location()).Unix()
	if e.totalsCache == nil {
		e.totalsCache = map[string]cachedTotals{}
	}
	ttl := max(int64(15), int64(e.interval.Seconds()))
	for key, item := range e.totalsCache {
		if now.Unix()-item.At >= ttl {
			delete(e.totalsCache, key)
		}
	}
	siteKey := textNumber(start) + ":site"
	site, ok := e.totalsCache[siteKey]
	if !ok {
		rows, err := e.main.selectRows(ctx, "SELECT COALESCE(SUM(money),0) AS today_total_rmb FROM top_ups WHERE complete_time >= ? AND complete_time < ? AND status = ? AND amount > 0 AND payment_provider IN (?, ?)", start, start+86400, "success", "epay", "admin")
		if err != nil {
			return errors.New("recharge totals unavailable; totals shown as unknown")
		}
		site = cachedTotals{At: now.Unix(), Fields: rows[0]}
		e.totalsCache[siteKey] = site
	}
	customerKey := textNumber(start) + ":" + event.Entity
	customer, ok := e.totalsCache[customerKey]
	if !ok {
		rows, err := e.main.selectRows(ctx, "SELECT COALESCE(SUM(CASE WHEN complete_time >= ? AND complete_time < ? THEN money ELSE 0 END),0) AS customer_today_rmb, COALESCE(SUM(money),0) AS customer_total_rmb FROM top_ups WHERE user_id = ? AND status = ? AND amount > 0 AND payment_provider IN (?, ?)", start, start+86400, integer(event.Entity), "success", "epay", "admin")
		if err != nil {
			return errors.New("recharge totals unavailable; totals shown as unknown")
		}
		customer = cachedTotals{At: now.Unix(), Fields: rows[0]}
		e.totalsCache[customerKey] = customer
	}
	for k, v := range site.Fields {
		event.Fields[k] = fmt.Sprintf("%.2f", number(v))
	}
	for k, v := range customer.Fields {
		event.Fields[k] = fmt.Sprintf("%.2f", number(v))
	}
	return nil
}

func (e *Engine) deliver(ctx context.Context, now time.Time) error {
	e.store.mu.Lock()
	index := -1
	for i, d := range e.store.state.Deliveries {
		if d.Status == "pending" && d.NextAt <= now.Unix() {
			index = i
			break
		}
	}
	if index < 0 {
		e.store.mu.Unlock()
		return nil
	}
	next := cloneState(e.store.state)
	d := next.Deliveries[index]
	enabled := d.RuleID == "test"
	for _, r := range next.Rules {
		if r.ID == d.RuleID && r.Enabled {
			enabled = true
		}
	}
	if !enabled {
		next.Deliveries[index].Status = "cancelled"
		next.Deliveries[index].Reason = "Rule disabled or removed"
		err := e.store.save(next)
		e.store.mu.Unlock()
		return err
	}
	target, ok := e.targets[d.Target]
	if !ok {
		e.store.mu.Unlock()
		return errors.New("delivery recipient unavailable")
	}
	next.Deliveries[index].Attempts++
	next.Deliveries[index].NextAt = now.Unix() + 60
	if err := e.store.save(next); err != nil {
		e.store.mu.Unlock()
		return err
	}
	e.store.mu.Unlock()
	err := e.sender.Send(ctx, target, d.Title, d.Body)
	e.store.mu.Lock()
	defer e.store.mu.Unlock()
	next = cloneState(e.store.state)
	for i := range next.Deliveries {
		if next.Deliveries[i].ID != d.ID {
			continue
		}
		item := &next.Deliveries[i]
		if err == nil {
			item.Status = "sent"
			item.Reason = ""
		} else {
			item.Reason = err.Error()
			if item.Attempts >= 3 {
				item.Status = "failed"
			} else {
				item.NextAt = now.Unix() + int64(30*(1<<item.Attempts))
			}
		}
	}
	return e.store.save(next)
}

func (e *Engine) updateRules(rules []Rule, version int64, now time.Time) error {
	if err := validateRules(rules, e.targets); err != nil {
		return err
	}
	e.store.mu.Lock()
	defer e.store.mu.Unlock()
	if version != e.store.state.RulesVersion {
		return errors.New("Settings changed; reload before saving")
	}
	next := cloneState(e.store.state)
	oldSources := activeSources(next.Rules)
	unchanged := map[string]bool{}
	for i := range rules {
		rules[i].Since = now.Unix()
		for _, old := range next.Rules {
			if old.ID != rules[i].ID {
				continue
			}
			candidate := rules[i]
			candidate.Since = old.Since
			a, _ := json.Marshal(candidate)
			b, _ := json.Marshal(old)
			if string(a) == string(b) {
				rules[i].Since = old.Since
				unchanged[old.ID] = true
			} else {
				for key := range next.Windows {
					if strings.HasPrefix(key, old.ID+":") {
						delete(next.Windows, key)
					}
				}
				for key := range next.Cooldowns {
					if strings.HasPrefix(key, old.ID+":") {
						delete(next.Cooldowns, key)
					}
				}
			}
		}
	}
	next.Rules = rules
	next.RulesVersion++
	// Pending deliveries belong to the exact configuration that rendered them.
	for i := range next.Deliveries {
		d := &next.Deliveries[i]
		if d.Status != "pending" || d.RuleID == "test" {
			continue
		}
		if unchanged[d.RuleID] {
			continue
		}
		d.Status = "cancelled"
		d.Reason = "Rule disabled, changed or removed"
	}

	for _, source := range activeSources(rules) {
		if !slices.Contains(oldSources, source) {
			delete(next.Cursors, source)
			delete(next.Snapshots, source)
			delete(next.Sources, source)
		}
	}
	if err := e.store.save(next); err != nil {
		return errors.New("Notification state could not be saved")
	}
	return nil
}
