package service

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

func TestLoadAndRenderRechargeNotice(t *testing.T) {
	require.NoError(t, i18n.Init())
	previousDB := model.DB
	database, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, database.AutoMigrate(&model.User{}, &model.TopUp{}))
	model.DB = database
	t.Cleanup(func() { model.DB = previousDB })

	user := model.User{
		Username: "alice", DisplayName: "Alice Chen", Email: "alice@example.com",
		Quota: 8_000_000, Status: common.UserStatusEnabled, AffCode: "alice-aff",
	}
	require.NoError(t, database.Create(&user).Error)
	for _, topUp := range []model.TopUp{
		{UserId: user.Id, Amount: 10, Money: 1.6, TradeNo: "paid-small", PaymentProvider: model.PaymentProviderEpay, Status: common.TopUpStatusSuccess},
		{UserId: user.Id, Amount: 300, Money: 36, TradeNo: "paid-before", PaymentProvider: model.PaymentProviderEpay, Status: common.TopUpStatusSuccess},
		{UserId: user.Id, Amount: 0, Money: 99, TradeNo: "subscription", Status: common.TopUpStatusSuccess},
		{UserId: user.Id, Amount: 5, Money: 36.5, TradeNo: "pending", PaymentProvider: model.PaymentProviderEpay, Status: common.TopUpStatusPending},
		{UserId: user.Id, Amount: 5_000_000, Money: 1, TradeNo: "admin-credit", PaymentProvider: model.PaymentProviderAdmin, Status: common.TopUpStatusSuccess},
	} {
		require.NoError(t, database.Create(&topUp).Error)
	}
	smallPaidNotice, err := loadRechargeNotice("paid-small")
	require.NoError(t, err)
	assert.InDelta(t, 1.6, smallPaidNotice.PaidRMB, 0.001)
	assert.Equal(t, 5_000_000, smallPaidNotice.AddedQuota)
	paidNotice, err := loadRechargeNotice("paid-before")
	require.NoError(t, err)
	assert.InDelta(t, 36, paidNotice.PaidRMB, 0.001)
	assert.Equal(t, 150_000_000, paidNotice.AddedQuota)

	notice, err := loadRechargeNotice("admin-credit")
	require.NoError(t, err)
	assert.Equal(t, user.Id, notice.CustomerID)
	assert.Equal(t, "Alice Chen", notice.CustomerName)
	assert.Equal(t, "alice@example.com", notice.Email)
	assert.Equal(t, 5_000_000, notice.AddedQuota)
	assert.Equal(t, 8_000_000, notice.RemainingQuota)
	assert.InDelta(t, 1, notice.PaidRMB, 0.001)
	assert.InDelta(t, 38.6, notice.CumulativePaidRMB, 0.001)

	title, content := renderRechargeNotice("zh-CN", notice)
	assert.Contains(t, title, "Alice Chen")
	assert.True(t, strings.HasPrefix(content, "本次充值 RMB：¥1.00\n邮箱：alice@example.com\n"))
	assert.NotContains(t, content, "Alice Chen")
	assert.NotContains(t, content, "ID：")
	assert.Contains(t, content, "alice@example.com")
	assert.Contains(t, content, "¥1.00")
	assert.Contains(t, content, "¥38.60")

	t.Setenv("EPAY_INVOICE_DIR", t.TempDir())
	order := model.TopUp{UserId: user.Id, Amount: 100, Money: 12.12, TradeNo: "INVUSR1NOtest123", PaymentProvider: model.PaymentProviderEpay, Status: common.TopUpStatusSuccess}
	invoice := EpayInvoice{Company: "  Example Inc  ", TaxID: " 123456789012345abc ", Email: " billing@example.com "}
	require.True(t, invoice.Normalize())
	invoice.Terms = &operation_setting.EpayInvoiceTerms{Kind: "special", FeeBPS: 325}
	require.Equal(t, "billing@example.com", invoice.Email)
	for _, email := range []string{"", "bad@", "bad@domain", "one@example.com,two@example.com", "a\nb@example.com", "User <a@example.com>"} {
		bad := invoice
		bad.Email = email
		require.False(t, bad.Normalize())
	}
	require.Equal(t, "123456789012345ABC", invoice.TaxID)
	require.NoError(t, SaveEpayInvoice(order.TradeNo, invoice))
	require.Error(t, SaveEpayInvoice(order.TradeNo, invoice))
	require.Error(t, SaveEpayInvoice("../invalid", invoice))
	require.NoError(t, database.Create(&order).Error)
	loaded, err := LoadEpayInvoice(order.TradeNo)
	require.NoError(t, err)
	assert.Equal(t, invoice, *loaded)
	legacyPath, err := invoicePath("INVUSR1NOlegacy")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(legacyPath, []byte(`{"company":"Example Inc","tax_id":"123456789012345ABC"}`), 0600))
	legacy, err := LoadEpayInvoice("INVUSR1NOlegacy")
	require.NoError(t, err)
	assert.Equal(t, &operation_setting.EpayInvoiceTerms{Kind: "ordinary", FeeBPS: 100}, legacy.Terms)
	info, err := loadRechargeNotice(order.TradeNo)
	require.NoError(t, err)
	title, content = renderConfiguredRechargeNotice("zh-CN", info, setting.BarkEventTemplate{Title: "到账", Body: "¥{{PaidRMB}}"})
	assert.Contains(t, title, "专票")
	assert.Contains(t, title, "3.25%")
	assert.NotContains(t, title, "普票")
	assert.True(t, strings.HasPrefix(content, "¥12.12"))
	assert.Contains(t, content, order.TradeNo)
	assert.NotContains(t, content, invoice.TaxID)
	assert.NotContains(t, content, invoice.Company)
	assert.NotContains(t, content, invoice.Email)
}

func TestBarkRechargeDatabaseMatrix(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			var driver gorm.Dialector
			switch dialect {
			case "sqlite":
				driver = sqlite.Open(":memory:")
			case "mysql":
				dsn := os.Getenv("TEST_MYSQL_DSN")
				if dsn == "" {
					t.Skip("TEST_MYSQL_DSN is not configured")
				}
				driver = mysql.Open(dsn)
			case "postgres":
				dsn := os.Getenv("TEST_POSTGRES_DSN")
				if dsn == "" {
					t.Skip("TEST_POSTGRES_DSN is not configured")
				}
				driver = postgres.Open(dsn)
			}
			db, err := gorm.Open(driver, &gorm.Config{NamingStrategy: schema.NamingStrategy{TablePrefix: fmt.Sprintf("bark_%d_", time.Now().UnixNano())}})
			require.NoError(t, err)
			sqlDB, err := db.DB()
			require.NoError(t, err)
			previousDB := model.DB
			model.DB = db
			common.OptionMapRWMutex.Lock()
			previousOptions := common.OptionMap
			common.OptionMap = make(map[string]string)
			common.OptionMapRWMutex.Unlock()
			t.Cleanup(func() {
				model.DB = previousDB
				common.OptionMapRWMutex.Lock()
				common.OptionMap = previousOptions
				common.OptionMapRWMutex.Unlock()
				assert.NoError(t, db.Migrator().DropTable(&model.TopUp{}, &model.Option{}))
				assert.NoError(t, sqlDB.Close())
			})
			require.NoError(t, db.AutoMigrate(&model.TopUp{}, &model.Option{}))
			// UTC 16:00 is Beijing midnight; creation time must not decide the day.
			start := time.Date(2026, 12, 1, 16, 0, 0, 0, time.UTC)
			for index, order := range []model.TopUp{
				{UserId: 1, Amount: 300, Money: 36, Status: common.TopUpStatusSuccess, CompleteTime: start.Unix(), CreateTime: start.Add(-48 * time.Hour).Unix()},
				{UserId: 1, Amount: 5_000_000, Money: 1, PaymentProvider: model.PaymentProviderAdmin, Status: common.TopUpStatusSuccess, CompleteTime: start.Add(time.Hour).Unix()},
				{UserId: 2, Amount: 10, Money: 1.6, Status: common.TopUpStatusSuccess, CompleteTime: start.Add(24*time.Hour - time.Second).Unix()},
				{UserId: 1, Amount: 300, Money: 99, Status: common.TopUpStatusSuccess, CompleteTime: start.Add(-time.Second).Unix()},
				{UserId: 1, Amount: 300, Money: 100, Status: common.TopUpStatusSuccess, CompleteTime: start.Add(24 * time.Hour).Unix()},
				{UserId: 1, Amount: 300, Money: 500, Status: common.TopUpStatusPending, CompleteTime: start.Unix()},
				{UserId: 1, Amount: 0, Money: 600, Status: common.TopUpStatusSuccess, CompleteTime: start.Unix()},
			} {
				order.TradeNo = fmt.Sprintf("order-%d", index)
				require.NoError(t, db.Create(&order).Error)
			}
			notice := &rechargeNotice{CustomerID: 1}
			require.NoError(t, loadDailyRechargeTotals(notice, start))
			assert.Equal(t, "2026-12-02", notice.Date)
			assert.Equal(t, "38.60", notice.TodayPaidRMB)
			assert.Equal(t, "37.00", notice.CustomerTodayPaidRMB)
			require.NoError(t, i18n.Init())
			_, body := renderRechargeNotice("zh-CN", notice)
			assert.Contains(t, body, "全站今日累计充值（北京时间 2026-12-02）：¥38.60")
			require.NoError(t, loadDailyRechargeTotals(notice, start.Add(24*time.Hour)))
			assert.Equal(t, "100.00", notice.TodayPaidRMB)
			require.NoError(t, loadDailyRechargeTotals(notice, start.Add(48*time.Hour)))
			assert.Equal(t, "0.00", notice.TodayPaidRMB)

			raw := `{"recharge":{"enabled":false,"title":"{{Name}}","body":"{{TodayPaidRMB}}"},"channel_error":{"enabled":true,"title":"#{{ID}}","body":"{{ErrorCode}} / {{StatusCode}}"}}`
			require.NoError(t, model.UpdateOption(setting.BarkNotificationsOptionKey, raw))
			var saved model.Option
			require.NoError(t, db.First(&saved, &model.Option{Key: setting.BarkNotificationsOptionKey}).Error)
			assert.Equal(t, raw, saved.Value)
			assert.False(t, setting.GetBarkNotifications().Recharge.Enabled)
			model.DB = nil
			QueueRechargeNotification("disabled-must-not-query")
			model.DB = db
			parsed, err := setting.ParseBarkNotifications(saved.Value)
			require.NoError(t, err)
			assert.Equal(t, parsed, setting.GetBarkNotifications())
			require.Error(t, model.UpdateOption(setting.BarkNotificationsOptionKey, `{"recharge":{"body":"{{SQL}}"}}`))
			assert.Equal(t, parsed, setting.GetBarkNotifications())
			// A failed database write must not appear as a successful live update.
			require.NoError(t, db.Migrator().DropTable(&model.Option{}))
			require.Error(t, model.UpdateOption(setting.BarkNotificationsOptionKey, `{}`))
			assert.Equal(t, parsed, setting.GetBarkNotifications())
		})
	}
}

func TestBarkTemplateValidationAndRendering(t *testing.T) {
	for _, raw := range []string{`null`, `[]`, `{`, `{"recharge":{"enabled":"yes"}}`, `{"recharge":{"body":"{{SQL}}"}}`, `{"recharge":{"body":"{{Name"}}`, `{"channel_error":{"body":"{{Email}}"}}`, `{"recharge":{"body":"{{.Name}}"}}`, `{"recharge":{"title":"` + strings.Repeat("x", 513) + `"}}`, `{"recharge":{"body":"` + strings.Repeat("x", 8193) + `"}}`} {
		_, err := setting.ParseBarkNotifications(raw)
		require.Error(t, err)
	}
	values := map[string]any{"Name": "{{Email}}", "Email": "private@example.com", "PaidRMB": "36.00"}
	assert.Equal(t, "{{Email}} paid ¥36.00", setting.RenderBarkTemplate("{{Name}} paid ¥{{PaidRMB}}", "fallback", values))
	assert.Equal(t, "fallback", setting.RenderBarkTemplate(" \n ", "fallback", values))
	assert.True(t, setting.DefaultBarkNotifications().Recharge.NeedsDailyRechargeTotal())
	assert.False(t, (setting.BarkEventTemplate{Title: "{{Name}}", Body: "{{PaidRMB}}"}).NeedsDailyRechargeTotal())
	assert.True(t, (setting.BarkEventTemplate{Title: "{{TodayPaidRMB}}", Body: "{{PaidRMB}}"}).NeedsDailyRechargeTotal())
}
