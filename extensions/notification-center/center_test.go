package main

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeSender struct {
	calls int
	fail  bool
}

func (f *fakeSender) Send(context.Context, Target, string, string) error {
	f.calls++
	if f.fail {
		return errors.New("delivery unavailable")
	}
	return nil
}

func fixture(t *testing.T, dialect, dsn string) (*Engine, *sql.DB) {
	t.Helper()
	driver := dialect
	if dialect == "postgres" {
		driver = "pgx"
	}
	db, err := sql.Open(driver, dsn)
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	for _, table := range []string{"users", "channels", "top_ups", "subscription_orders", "audit_logs", "logs", "redemptions", "user_subscriptions"} {
		_, err = db.Exec("DROP TABLE IF EXISTS " + table)
		require.NoError(t, err)
	}
	schemas := []string{
		"users (id INTEGER PRIMARY KEY,username TEXT,display_name TEXT,email TEXT,quota BIGINT,status INTEGER,role INTEGER,deleted_at TEXT)",
		"channels (id INTEGER PRIMARY KEY,name TEXT,status INTEGER)",
		"top_ups (id INTEGER PRIMARY KEY,user_id INTEGER,amount BIGINT,money DECIMAL(18,6),payment_provider TEXT,payment_method TEXT,complete_time BIGINT,status TEXT)",
		"subscription_orders (id INTEGER PRIMARY KEY,user_id INTEGER,plan_id INTEGER,money DECIMAL(18,6),payment_provider TEXT,complete_time BIGINT,status TEXT)",
		"audit_logs (id INTEGER PRIMARY KEY,event_id TEXT,user_id INTEGER,username TEXT,created_at BIGINT,action TEXT,success BOOLEAN,other TEXT)",
		"logs (id INTEGER PRIMARY KEY,created_at BIGINT,type INTEGER,channel INTEGER,other TEXT)",
		"redemptions (id INTEGER PRIMARY KEY,name TEXT,status INTEGER,quota BIGINT,used_user_id INTEGER,redeemed_time BIGINT)",
		"user_subscriptions (id INTEGER PRIMARY KEY,user_id INTEGER,plan_id INTEGER,end_time BIGINT,status TEXT)",
	}
	for _, schema := range schemas {
		_, err = db.Exec("CREATE TABLE " + schema)
		require.NoError(t, err)
	}
	source, err := openSource(dialect, dsn)
	require.NoError(t, err)
	t.Cleanup(func() { source.db.Close() })
	store, err := openStore(filepath.Join(t.TempDir(), "state.json"))
	require.NoError(t, err)
	t.Cleanup(store.Close)
	return &Engine{store: store, main: source, logs: source, targets: map[string]Target{"phone": {ID: "phone", Name: "Phone", URL: "https://bark.invalid/device", Key: strings.Repeat("k", 32)}}, sender: &fakeSender{}, interval: 30 * time.Second}, db
}

func rule(kind string) Rule {
	return Rule{ID: strings.ReplaceAll(kind, ".", "_"), Name: kind, Event: kind, Enabled: true, Target: "phone", Window: 60, Threshold: 2, Body: "{{event}} #{{entity_id}}", EntityIDs: []int64{}, Conditions: []Condition{}}
}

func TestReadOnlyDatabaseMatrix(t *testing.T) {
	cases := []struct{ dialect, dsn string }{{"sqlite", filepath.Join(t.TempDir(), "source.db")}, {"mysql", os.Getenv("TEST_MYSQL_DSN")}, {"postgres", os.Getenv("TEST_POSTGRES_DSN")}}
	for _, tc := range cases {
		t.Run(tc.dialect, func(t *testing.T) {
			if tc.dsn == "" {
				if os.Getenv("REQUIRE_DATABASE_MATRIX") == "1" {
					t.Fatal("database matrix DSN missing")
				}
				t.Skip("set test DSN for remote engine")
			}
			e, db := fixture(t, tc.dialect, tc.dsn)
			ctx := context.Background()
			exec := func(query string) { t.Helper(); _, err := db.Exec(query); require.NoError(t, err) }
			now := time.Date(2026, 12, 2, 16, 0, 5, 0, time.UTC)
			exec("INSERT INTO users VALUES (1,'alice','Alice','alice@example.invalid',155000000,1,1,NULL)")
			exec("INSERT INTO channels VALUES (115,'Channel 115',1)")
			exec(fmt.Sprintf("INSERT INTO top_ups VALUES (1,1,300,36,'epay','alipay',%d,'success'),(2,1,100,12,'epay','alipay',0,'pending')", now.Unix()))
			exec("INSERT INTO redemptions VALUES (1,'Gift',1,500000,0,0)")
			exec(fmt.Sprintf("INSERT INTO user_subscriptions VALUES (1,1,4,%d,'active')", now.Unix()+100))
			rules := []Rule{}
			for _, spec := range catalog {
				r := rule(spec.ID)
				if r.Event == "balance.low" {
					r.EntityIDs = []int64{1}
					r.Threshold = 100
				}
				if r.Event == "recharge.received" {
					r.Body = "{{amount_rmb}}|{{balance_added}}|{{today_total_rmb}}|{{customer_total_rmb}}|{{remaining_balance}}"
				}
				rules = append(rules, r)
			}
			require.NoError(t, e.updateRules(rules, 0, now))
			require.NoError(t, e.poll(ctx, now))
			require.Empty(t, e.store.state.Pending)
			require.NoError(t, e.poll(ctx, now.Add(time.Second)))
			require.Empty(t, e.store.state.Pending, "baseline replay must not notify history")
			for key, status := range e.store.state.Sources {
				require.Empty(t, status.Error, key)
			}

			// Even the fixture's writable credentials cannot write through a source transaction.
			tx, err := e.main.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
			require.NoError(t, err)
			_, err = tx.Exec("UPDATE users SET quota=0 WHERE id=1")
			require.Error(t, err)
			require.NoError(t, tx.Rollback())
			_, err = e.main.selectRows(ctx, "UPDATE users SET quota=0")
			require.Error(t, err)
			if tc.dialect != "mysql" {
				_, err = e.main.db.Exec("DELETE FROM users")
				require.Error(t, err)
			}
			var quota int64
			require.NoError(t, db.QueryRow("SELECT quota FROM users WHERE id=1").Scan(&quota))
			assert.Equal(t, int64(155000000), quota)

			exec(fmt.Sprintf("UPDATE top_ups SET status='success',complete_time=%d WHERE id=2", now.Unix()+2))
			exec(fmt.Sprintf("INSERT INTO top_ups VALUES (3,1,5000000,1,'admin','admin',%d,'success'),(4,1,999,999,'stripe','card',%d,'success'),(5,1,100,5,'epay','alipay',%d,'success')", now.Unix()+2, now.Unix()+2, now.Unix()-10))
			exec("INSERT INTO users VALUES (2,'bob','','bob@example.invalid',1000000,1,1,NULL)")
			exec("UPDATE users SET status=2,role=10,quota=25000000 WHERE id=1")
			exec("UPDATE channels SET status=3 WHERE id=115")
			exec(fmt.Sprintf("UPDATE redemptions SET status=3,used_user_id=1,redeemed_time=%d WHERE id=1", now.Unix()+2))
			exec(fmt.Sprintf("UPDATE user_subscriptions SET end_time=%d WHERE id=1", now.Unix()+200))
			exec(fmt.Sprintf("INSERT INTO subscription_orders VALUES (1,1,4,10,'stripe',%d,'success')", now.Unix()+2))
			for i, entry := range []struct{ action, params string }{{"user.quota_subtract", `{"target_user_id":1,"target_username":"alice","from":155000000,"to":25000000}`}, {"option.update", `{"key":"SecretSetting","value":"do-not-send"}`}, {"channel.update", `{"id":115,"name":"Channel 115","changed_fields":["status"],"key":"do-not-send"}`}} {
				exec(fmt.Sprintf("INSERT INTO audit_logs VALUES (%d,'event',9,'admin',%d,'%s',true,'%s')", i+1, now.Unix()+2, entry.action, `{"op":{"params":`+entry.params+`}}`))
			}
			exec(fmt.Sprintf(`INSERT INTO logs VALUES (1,%d,5,115,'{"error_code":"rate_limit","status_code":429}'),(2,%d,2,115,'{}'),(3,%d,5,115,'{"admin_info":{"upstream_error":{"error_code":"rate_limit","status_code":429}}}')`, now.Unix()+2, now.Unix()+2, now.Unix()+3))
			require.NoError(t, e.poll(ctx, now.Add(4*time.Second)))
			for key, status := range e.store.state.Sources {
				require.Empty(t, status.Error, key)
			}
			require.NoError(t, e.process(ctx, now.Add(4*time.Second)))
			kinds := map[string]int{}
			for _, d := range e.store.state.Deliveries {
				if d.Status == "pending" {
					kinds[d.Event]++
				}
				assert.NotContains(t, d.Body, "do-not-send")
			}
			for _, kind := range []string{"recharge.received", "balance.adjusted", "channel.errors", "channel.disabled", "user.created", "user.changed", "redemption.used", "subscription.purchased", "subscription.renewed", "channel.changed", "settings.changed", "balance.low"} {
				assert.Positive(t, kinds[kind], kind)
			}
			assert.Equal(t, 1, kinds["channel.errors"], "successful log between failures must not reset rolling count")
			found := false
			for _, d := range e.store.state.Deliveries {
				if strings.HasPrefix(d.Body, "1.00|10.000000|") {
					assert.Equal(t, "1.00|10.000000|49.00|54.00|50.000000", d.Body)
					found = true
				}
			}
			assert.True(t, found, "admin $10 is stored RMB 1; daily excludes previous Beijing day and Stripe")
			before := len(e.store.state.Deliveries)
			require.NoError(t, e.poll(ctx, now.Add(5*time.Second)))
			require.NoError(t, e.process(ctx, now.Add(5*time.Second)))
			assert.Len(t, e.store.state.Deliveries, before, "replayed rows do not duplicate notifications")
			exec("UPDATE channels SET status=1 WHERE id=115")
			exec("UPDATE user_subscriptions SET status='expired' WHERE id=1")
			exec("DELETE FROM users WHERE id=2")
			require.NoError(t, e.poll(ctx, now.Add(6*time.Second)))
			require.NoError(t, e.process(ctx, now.Add(6*time.Second)))
			kinds = map[string]int{}
			for _, d := range e.store.state.Deliveries {
				kinds[d.Event]++
			}
			assert.Equal(t, 1, kinds["channel.restored"])
			assert.Equal(t, 1, kinds["subscription.expired"])
			assert.Equal(t, 2, kinds["user.changed"])
			// A failed snapshot cannot imply mass deletions; cursor/snapshot stay intact.
			previous := cloneState(e.store.state)
			exec("DROP TABLE users")
			require.NoError(t, e.poll(ctx, now.Add(7*time.Second)))
			assert.NotEmpty(t, e.store.state.Sources["users"].Error)
			assert.Equal(t, previous.Snapshots["users"], e.store.state.Snapshots["users"])
			var version string
			query := "SELECT version()"
			if tc.dialect == "sqlite" {
				query = "SELECT sqlite_version()"
			}
			require.NoError(t, db.QueryRow(query).Scan(&version))
			t.Log(version)
		})
	}
}

func TestQueueRulesAndPersistence(t *testing.T) {
	e, db := fixture(t, "sqlite", filepath.Join(t.TempDir(), "source.db"))
	_ = db
	now := time.Unix(1000, 0)
	r := rule("channel.errors")
	r.Cooldown = 60
	require.NoError(t, e.updateRules([]Rule{r}, 0, now))
	require.Error(t, e.updateRules([]Rule{r}, 0, now))
	invalid := r
	invalid.Body = "{{secret}}"
	require.Error(t, e.updateRules([]Rule{invalid}, 1, now))
	// Late arrivals preserve newer timestamps and stale errors cannot trigger.
	for i, at := range []int64{1010, 1005, 1011, 900} {
		e.store.state.Pending = append(e.store.state.Pending, newEvent(fmt.Sprint(i), "channel.errors", "115", at, Row{"error_code": "429"}, now))
	}
	require.NoError(t, e.process(context.Background(), time.Unix(1012, 0)))
	require.Len(t, e.store.state.Deliveries, 2)
	assert.Equal(t, "pending", e.store.state.Deliveries[0].Status)
	assert.Equal(t, "suppressed", e.store.state.Deliveries[1].Status)
	sender := e.sender.(*fakeSender)
	sender.fail = true
	for _, at := range []int64{1012, 1072, 1192} {
		require.NoError(t, e.deliver(context.Background(), time.Unix(at, 0)))
	}
	assert.Equal(t, 3, sender.calls)
	assert.Equal(t, "failed", e.store.state.Deliveries[0].Status)
	_, err := openStore(e.store.path)
	require.Error(t, err, "single owner prevents duplicate senders")
	e.store.Close()
	reopened, err := openStore(e.store.path)
	require.NoError(t, err)
	defer reopened.Close()
	assert.Equal(t, e.store.state.Deliveries, reopened.state.Deliveries)
}

func TestSourceFileUnchangedAndStateIsolation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "source.db")
	e, _ := fixture(t, "sqlite", path)
	before, err := os.ReadFile(path)
	require.NoError(t, err)
	_, err = e.main.selectRows(context.Background(), "SELECT id FROM users")
	require.NoError(t, err)
	require.NoError(t, e.updateRules([]Rule{rule("user.created")}, 0, time.Now()))
	require.NoError(t, e.poll(context.Background(), time.Now()))
	after, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, sha256.Sum256(before), sha256.Sum256(after))
	require.Error(t, validateStateIsolation(filepath.Join(filepath.Dir(path), "state.json"), path))
	alias := filepath.Join(t.TempDir(), "alias")
	require.NoError(t, os.Symlink(filepath.Dir(path), alias))
	require.Error(t, validateStateIsolation(filepath.Join(alias, "state.json"), path))
}

func TestAuthenticationAndEncryptedBark(t *testing.T) {
	e, _ := fixture(t, "sqlite", filepath.Join(t.TempDir(), "source.db"))
	secret := strings.Repeat("s", 40)
	server := &Server{engine: e, origin: "https://notify.example.invalid", tokenHash: sha256.Sum256([]byte(secret))}
	request := func(method, path, body, token, origin string, cookie *http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Origin", origin)
		req.Header.Set("X-Notification-Center", "1")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		server.ServeHTTP(w, req)
		return w
	}
	assert.Equal(t, 401, request("GET", "/api/state", "", secret, "", nil).Code, "bootstrap token is not an API session")
	assert.Equal(t, 403, request("POST", "/api/login", "", secret, "https://evil.invalid", nil).Code)
	login := request("POST", "/api/login", "", secret, server.origin, nil)
	require.Equal(t, 200, login.Code)
	cookie := login.Result().Cookies()[0]
	assert.True(t, cookie.Secure && cookie.HttpOnly)
	assert.Equal(t, http.SameSiteStrictMode, cookie.SameSite)
	state := request("GET", "/api/state", "", "", "", cookie)
	assert.Equal(t, 200, state.Code)
	assert.NotContains(t, state.Body.String(), e.targets["phone"].Key)
	assert.NotContains(t, state.Body.String(), "https://bark.invalid")
	assert.Equal(t, 403, request("PUT", "/api/rules", `{"version":0,"rules":[]}`, "", "", cookie).Code)
	assert.Equal(t, 200, request("POST", "/api/logout", "", "", server.origin, cookie).Code)
	assert.Equal(t, 401, request("GET", "/api/state", "", "", "", cookie).Code)
	login = request("POST", "/api/login", "", secret, server.origin, nil)
	cookie = login.Result().Cookies()[0]
	key := sha256.Sum256([]byte(cookie.Value))
	server.sessions[key] = Session{Created: time.Now().Unix() - 28801, LastSeen: time.Now().Unix()}
	assert.Equal(t, 401, request("GET", "/api/state", "", "", "", cookie).Code)
	for range 20 {
		assert.Equal(t, 401, request("POST", "/api/login", "", "wrong", server.origin, nil).Code)
	}
	assert.Equal(t, 429, request("POST", "/api/login", "", secret, server.origin, nil).Code)

	target := e.targets["phone"]
	applicationCode := 200
	receiver := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		encrypted, err := base64.StdEncoding.DecodeString(r.URL.Query().Get("ciphertext"))
		require.NoError(t, err)
		block, err := aes.NewCipher([]byte(target.Key))
		require.NoError(t, err)
		gcm, err := cipher.NewGCM(block)
		require.NoError(t, err)
		plain, err := gcm.Open(nil, []byte(r.URL.Query().Get("iv")), encrypted, nil)
		require.NoError(t, err)
		var payload map[string]string
		require.NoError(t, json.Unmarshal(plain, &payload))
		assert.Equal(t, "Customer recharge", payload["title"])
		assert.Equal(t, "RMB 36", payload["body"])
		assert.NotContains(t, r.URL.String(), "Customer")
		fmt.Fprintf(w, `{"code":%d}`, applicationCode)
	}))
	defer receiver.Close()
	target.URL = receiver.URL + "/device"
	sender := BarkSender{client: receiver.Client()}
	require.NoError(t, sender.Send(context.Background(), target, "Customer recharge", "RMB 36"))
	applicationCode = 400
	require.Error(t, sender.Send(context.Background(), target, "Customer recharge", "RMB 36"))
}

func TestDisabledSourceSeparateLogsAndPendingCancellation(t *testing.T) {
	e, db := fixture(t, "sqlite", filepath.Join(t.TempDir(), "main.db"))
	logs, writer := fixture(t, "sqlite", filepath.Join(t.TempDir(), "logs.db"))
	e.logs = logs.main
	now := time.Unix(2000, 0)
	ctx := context.Background()
	// No enabled rules means no table reads, even when a table is absent.
	_, err := db.Exec("DROP TABLE logs")
	require.NoError(t, err)
	require.NoError(t, e.poll(ctx, now))
	assert.Empty(t, e.store.state.Sources)
	_, err = db.Exec("INSERT INTO channels VALUES (115,'Channel',1)")
	require.NoError(t, err)
	r := rule("channel.errors")
	r.Threshold = 1
	r.Conditions = []Condition{{Field: "http_status", Op: "eq", Value: "429"}}
	require.NoError(t, e.updateRules([]Rule{r}, 0, now))
	require.NoError(t, e.poll(ctx, now))
	_, err = writer.Exec(`INSERT INTO logs VALUES (1,2001,5,115,'{"status_code":500}'),(2,2002,5,115,'{"status_code":429}')`)
	require.NoError(t, err)
	require.NoError(t, e.poll(ctx, now.Add(3*time.Second)))
	require.NoError(t, e.process(ctx, now.Add(3*time.Second)))
	require.Len(t, e.store.state.Deliveries, 1)
	assert.Equal(t, "pending", e.store.state.Deliveries[0].Status)
	// Same-second template edits cancel the old rendered message as well.
	r.Body = "Changed template"
	require.NoError(t, e.updateRules([]Rule{r}, 1, now.Add(3*time.Second)))
	assert.Equal(t, "cancelled", e.store.state.Deliveries[0].Status)
	require.NoError(t, e.deliver(ctx, now.Add(4*time.Second)))
	assert.Zero(t, e.sender.(*fakeSender).calls)
}
