package controller

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/Calcium-Ion/go-epay/epay"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestEpayTiersAndInvoice(t *testing.T) {
	db := setupManageUserTestDB(t)
	t.Setenv("LOG_SQL_DSN", "")
	require.NoError(t, model.InitLogDB())
	beforeOptions := common.OptionMap
	common.OptionMap = map[string]string{"BarkNotifications": `{"recharge":{"enabled":false}}`}
	t.Cleanup(func() { common.OptionMap = beforeOptions })
	gin.SetMode(gin.TestMode)
	t.Setenv("EPAY_INVOICE_DIR", t.TempDir())
	settings := operation_setting.GetPaymentSetting()
	before := *settings
	price, minAmount, methods := operation_setting.Price, operation_setting.MinTopUp, operation_setting.PayMethods
	address, merchant, key := operation_setting.PayAddress, operation_setting.EpayId, operation_setting.EpayKey
	t.Cleanup(func() {
		*settings = before
		operation_setting.Price, operation_setting.MinTopUp, operation_setting.PayMethods = price, minAmount, methods
		operation_setting.PayAddress, operation_setting.EpayId, operation_setting.EpayKey = address, merchant, key
	})
	operation_setting.Price, operation_setting.MinTopUp = 1, 10
	operation_setting.PayMethods = []map[string]string{{"type": "alipay", "name": "支付宝(只能选择上面预设档次才有折扣)"}}
	operation_setting.PayAddress, operation_setting.EpayId, operation_setting.EpayKey = "https://payments.invalid", "100", "test-only"
	settings.ComplianceConfirmed = true
	settings.ComplianceTermsVersion = operation_setting.CurrentComplianceTermsVersion
	settings.AmountDiscount = map[int]float64{10: 0.16}
	assert.Equal(t, "20.00", epayAmount(20, "default", nil))
	assert.Equal(t, int64(10), getMinTopup())
	settings.EpayTiered = true
	settings.EpayInvoice = true
	standard := operation_setting.EpayInvoiceTerms{Kind: "ordinary", FeeBPS: 100}
	assert.Equal(t, standard, settings.EpayInvoiceTerms)
	for _, bad := range []operation_setting.EpayInvoiceTerms{{Kind: "other", FeeBPS: 100}, {Kind: "ordinary", FeeBPS: -1}, {Kind: "special", FeeBPS: 10001}} {
		assert.False(t, bad.Valid())
	}
	require.NoError(t, db.Create(&model.User{Id: 42, Username: "epay_user", Group: "default", Quota: 0, Status: common.UserStatusEnabled}).Error)
	for amount, expected := range map[int64]string{
		7: "1.12", 50: "8.00", 62: "9.92", 63: "10.08", 70: "11.20", 71: "11.36", 72: "10.08", 100: "14.00", 180: "25.20", 214: "29.96", 215: "30.10", 249: "34.86",
		250: "30.00", 300: "36.00", 4200: "504.00", 5000: "600.00", 8333: "999.96", 8334: "1000.08", 9090: "1090.80",
		9091: "1000.01", 13000: "1430.00", 18181: "1999.91", 18182: "2000.02", 19999: "2199.89", 20000: "2000.00",
	} {
		assert.Equal(t, expected, epayAmount(amount, "default", nil))
	}
	assert.Equal(t, "8.08", epayAmount(50, "default", &service.EpayInvoice{Terms: epayInvoiceTerms()}))
	assert.Equal(t, "10.02", epayAmount(62, "default", &service.EpayInvoice{Terms: epayInvoiceTerms()}))
	assert.Equal(t, "30.26", epayAmount(214, "default", &service.EpayInvoice{Terms: epayInvoiceTerms()}))
	assert.Equal(t, "1010.01", epayAmount(9091, "default", &service.EpayInvoice{Terms: epayInvoiceTerms()}))
	settings.EpayInvoiceTerms = operation_setting.EpayInvoiceTerms{Kind: "special", FeeBPS: 0}
	assert.Equal(t, "8.00", epayAmount(50, "default", &service.EpayInvoice{Terms: epayInvoiceTerms()}))
	settings.EpayInvoiceTerms.FeeBPS = 325
	assert.Equal(t, "8.26", epayAmount(50, "default", &service.EpayInvoice{Terms: epayInvoiceTerms()}))
	assert.Equal(t, "8.00", epayAmount(50, "default", nil))
	request := func(handler gin.HandlerFunc, body string) string {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("id", 42)
		c.Set("group", "default")
		c.Request = httptest.NewRequest("POST", "/", strings.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		handler(c)
		return w.Body.String()
	}
	info := request(GetTopUpInfo, "")
	assert.Contains(t, info, `"epay_invoice_terms":{"kind":"special","fee_bps":325}`)
	assert.Contains(t, info, `"min_topup":7`)
	assert.Contains(t, info, `"amount_options":[10,30,100,500,1000,2000,10000,20000]`)
	assert.Contains(t, info, `"epay_presets":[10,30,100,500,1000,2000,10000,20000]`)
	assert.Equal(t, int64(7), getMinTopup())
	require.NoError(t, db.AutoMigrate(&model.Option{}))
	beforeGroups, beforeAllowed, beforeOverride := ratio_setting.GroupRatio2JSONString(), setting.UserUsableGroups2JSONString(), ratio_setting.GroupGroupRatio2JSONString()
	t.Cleanup(func() {
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(beforeGroups))
		require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(beforeAllowed))
		require.NoError(t, ratio_setting.UpdateGroupGroupRatioByJSONString(beforeOverride))
	})
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"demo":2,"second":1,"hidden":3}`))
	require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(`{"demo":"Demo","second":"Second"}`))
	setGroups := func(groups string) string {
		return request(UpdateOption, common.GetJsonString(map[string]string{"key": "payment_setting.epay_display_groups", "value": groups}))
	}
	assert.NotContains(t, info, "epay_display_groups")
	require.Contains(t, setGroups(`["demo","hidden","second"]`), `"success":true`)
	assert.Contains(t, request(GetTopUpInfo, ""), `"epay_display_groups":[{"name":"demo","ratio":2},{"name":"second","ratio":1}]`)
	require.NoError(t, ratio_setting.UpdateGroupGroupRatioByJSONString(`{"default":{"demo":1.5}}`))
	assert.Contains(t, request(GetTopUpInfo, ""), `"name":"demo","ratio":1.5`)
	assert.Contains(t, setGroups(`["auto"]`), `"success":false`)
	assert.Contains(t, setGroups(`["missing"]`), `"success":false`)
	require.Contains(t, setGroups(`[]`), `"success":true`)
	assert.NotContains(t, request(GetTopUpInfo, ""), "epay_display_groups")
	const noticeKey = "payment_setting.epay_invoice_notice"
	setNotice := func(text string) string {
		return request(UpdateOption, common.GetJsonString(map[string]string{"key": noticeKey, "value": text}))
	}
	assert.NotContains(t, info, "epay_invoice_notice")
	require.Contains(t, setNotice("  Contact support\nBefore paying  "), `"success":true`)
	assert.Contains(t, request(GetTopUpInfo, ""), `"epay_invoice_notice":"Contact support\nBefore paying"`)
	assert.Contains(t, setNotice(strings.Repeat("字", 501)), `"success":false`)
	settings.EpayInvoice = false
	assert.NotContains(t, request(GetTopUpInfo, ""), "epay_invoice_notice")
	settings.EpayInvoice = true
	require.Contains(t, setNotice("   "), `"success":true`)
	assert.NotContains(t, request(GetTopUpInfo, ""), "epay_invoice_notice")
	require.Contains(t, setNotice("Private wallet notice"), `"success":true`)
	settings.EpayPresets = nil // keep the original slice untouched during config reloads
	assert.Contains(t, request(UpdateOption, `{"key":"payment_setting.epay_usd_presets","value":"[10,1.5]"}`), `"success":false`)
	require.Contains(t, request(UpdateOption, `{"key":"payment_setting.epay_usd_presets","value":"[500,100,50,500,1]"}`), `"success":true`)
	var saved model.Option
	require.NoError(t, db.First(&saved, &model.Option{Key: "payment_setting.epay_usd_presets"}).Error)
	assert.Equal(t, "[1,50,100,500]", saved.Value)
	custom := request(GetTopUpInfo, "")
	assert.Contains(t, custom, `"epay_presets":[50,100,500,9091,20000]`)
	assert.Contains(t, custom, `"100":0.14`)
	assert.Contains(t, custom, `"500":0.12`)
	assert.Contains(t, custom, `"min":72,"max":249`)
	assert.Contains(t, request(RequestAmount, `{"amount":70}`), `"data":"11.20"`)
	assert.Contains(t, request(RequestEpay, `{"amount":70,"payment_method":"alipay","expected_money":"9.80"}`), `"message":"error"`)
	for _, amount := range []int{-1, 0, 1, 6} {
		invalid := fmt.Sprintf(`{"amount":%d,"payment_method":"alipay"}`, amount)
		assert.Contains(t, request(RequestAmount, invalid), `"message":"error"`)
		assert.Contains(t, request(RequestEpay, invalid), `"message":"error"`)
	}
	assert.NotContains(t, info, "预设档次")
	assert.Contains(t, request(RequestAmount, `{"amount":50}`), `"data":"8.00"`)
	const body = `{"amount":50,"payment_method":"alipay","expected_money":"8.26","invoice":{"company":"Example Inc","tax_id":"123456789012345ABC","email":"billing@example.com","terms":{"kind":"special","fee_bps":325}}}`
	for _, bad := range []string{strings.Replace(body, "special", "ordinary", 1), strings.Replace(body, "325", "324", 1), strings.Replace(body, "8.26", "8.00", 1)} {
		assert.Contains(t, request(RequestEpay, bad), `"message":"error"`)
	}
	for _, invalid := range []string{strings.Replace(body, "Example Inc", " ", 1), strings.Replace(body, "123456789012345ABC", "!", 1), strings.Replace(body, "50,", "0,", 1), strings.Replace(body, "billing@example.com", "bad", 1), strings.Replace(body, `,"email":"billing@example.com"`, "", 1)} {
		assert.Contains(t, request(RequestEpay, invalid), `"message":"error"`)
	}
	settings.EpayInvoice = false
	assert.Contains(t, request(RequestEpay, body), `"message":"error"`)
	settings.EpayInvoice = true
	res := request(RequestEpay, body)
	assert.NotContains(t, res, "Private wallet notice")
	assert.NotContains(t, res, "Example Inc")
	assert.NotContains(t, res, "123456789012345ABC")
	assert.NotContains(t, res, "billing@example.com")
	var result struct {
		Data map[string]string `json:"data"`
	}
	require.NoError(t, common.UnmarshalJsonStr(res, &result))
	require.Equal(t, "8.26", result.Data["money"], res)
	assert.NotContains(t, res, "fee_bps")
	settings.EpayInvoiceTerms = standard
	assert.NotContains(t, request(GetAllTopUps, ""), "Example Inc")
	trade := result.Data["out_trade_no"]
	callback := func(money string) string {
		params, err := epay.GenerateParamsWithError(map[string]string{"type": "alipay", "out_trade_no": trade, "trade_status": epay.StatusTradeSuccess, "money": money}, operation_setting.EpayKey)
		require.NoError(t, err)
		q := url.Values{}
		for k, v := range params {
			q.Set(k, v)
		}
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", "/?"+q.Encode(), nil)
		EpayNotify(c)
		return w.Body.String()
	}
	assert.Equal(t, "fail", callback("8.00"))
	require.Equal(t, "success", callback("8.26"))
	require.Equal(t, "success", callback("8.26"))
	assert.Contains(t, request(GetAllTopUps, ""), `"terms":{"kind":"special","fee_bps":325}`)
	assert.Contains(t, request(GetAllTopUps, ""), `"fee_rmb":"0.26"`)
	var user model.User
	require.NoError(t, db.First(&user, 42).Error)
	assert.Equal(t, 50*common.QuotaPerUnit, float64(user.Quota))
	assert.Contains(t, request(GetAllTopUps, ""), "billing@example.com")
	assert.NotContains(t, request(GetUserTopUps, ""), "billing@example.com")
	assert.Contains(t, request(GetAllTopUps, ""), "123456789012345ABC")
	assert.NotContains(t, request(GetUserTopUps, ""), "123456789012345ABC")
	assert.True(t, validEpayTiers(map[int]float64{10: 0.1}))
	assert.False(t, validEpayTiers(map[int]float64{}))
	assert.False(t, validEpayTiers(map[int]float64{0: 0.16}))
	assert.False(t, validEpayTiers(map[int]float64{1: 1, 10: 0}))
	assert.False(t, validEpayTiers(map[int]float64{1: 1.01}))
	assert.False(t, validEpayTiers(map[int]float64{1: 0.1, 10: 0.2}))
	require.Contains(t, request(UpdateOption, `{"key":"payment_setting.epay_usd_tiers","value":"{\"7\":0.5,\"20\":0.4}"}`), `"success":true`)
	assert.Contains(t, request(GetTopUpInfo, ""), `"epay_presets":[7,50,100,500]`)
	assert.Equal(t, "3.50", epayAmount(7, "default", nil))
	previousRatios := common.TopupGroupRatio2JSONString()
	t.Cleanup(func() { require.NoError(t, common.UpdateTopupGroupRatioByJSONString(previousRatios)) })
	require.NoError(t, common.UpdateTopupGroupRatioByJSONString(`{"default":1.25}`))
	operation_setting.Price = 2
	assert.Equal(t, "23.75", epayAmount(19, "default", nil))
	assert.Equal(t, "20.00", epayAmount(20, "default", nil))
	assert.Equal(t, "8.84", epayAmount(7, "default", &service.EpayInvoice{Terms: epayInvoiceTerms()}))
	t.Setenv("EPAY_INVOICE_DIR", "/dev/null/unwritable")
	settings.EpayInvoiceTerms = operation_setting.EpayInvoiceTerms{Kind: "special", FeeBPS: 325}
	assert.Contains(t, request(RequestEpay, strings.Replace(body, "8.26", "51.63", 1)), `"message":"error"`)
	var count int64
	require.NoError(t, db.Model(&model.TopUp{}).Count(&count).Error)
	assert.Equal(t, int64(1), count)
}

func TestTopUpQuotaValidation(t *testing.T) {
	oldQuotaPerUnit := common.QuotaPerUnit
	oldDisplayType := operation_setting.GetGeneralSetting().QuotaDisplayType
	common.QuotaPerUnit = 500000
	t.Cleanup(func() {
		common.QuotaPerUnit = oldQuotaPerUnit
		operation_setting.GetGeneralSetting().QuotaDisplayType = oldDisplayType
	})

	testCases := []struct {
		name        string
		displayType string
		amount      int64
		wantQuota   int
		wantErr     bool
	}{
		{
			name:        "currency amount below limit",
			displayType: operation_setting.QuotaDisplayTypeUSD,
			amount:      4294,
			wantQuota:   2_147_000_000,
		},
		{
			name:        "currency amount above limit",
			displayType: operation_setting.QuotaDisplayTypeUSD,
			amount:      4295,
			wantQuota:   2_147_500_000,
		},
		{
			name:        "token amount preserves settlement truncation",
			displayType: operation_setting.QuotaDisplayTypeTokens,
			amount:      2_147_500_000,
			wantQuota:   2_147_500_000,
		},
		{
			name:        "token amount above legacy int32 range",
			displayType: operation_setting.QuotaDisplayTypeTokens,
			amount:      4_294_500_000,
			wantQuota:   4_294_500_000,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			operation_setting.GetGeneralSetting().QuotaDisplayType = tc.displayType
			quota, err := getTopUpQuota(tc.amount)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.wantQuota, quota)
		})
	}
}

func TestValidateTopUpQuotaReturnsMaximumAmount(t *testing.T) {
	oldQuotaPerUnit := common.QuotaPerUnit
	oldDisplayType := operation_setting.GetGeneralSetting().QuotaDisplayType
	common.QuotaPerUnit = 500000
	operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeUSD
	t.Cleanup(func() {
		common.QuotaPerUnit = oldQuotaPerUnit
		operation_setting.GetGeneralSetting().QuotaDisplayType = oldDisplayType
	})

	maxAmount := decimal.NewFromInt(common.MaxWalletQuota).
		Div(decimal.NewFromFloat(common.QuotaPerUnit)).
		Floor().IntPart()

	_, err := validateTopUpQuota(maxAmount)
	require.NoError(t, err)
	_, err = validateTopUpQuota(maxAmount + 1)
	require.EqualError(t, err, fmt.Sprintf("Top-up amount cannot exceed %d", maxAmount))
}

func TestRequestAmountRejectsTopUpThatCannotBeSettled(t *testing.T) {
	oldQuotaPerUnit := common.QuotaPerUnit
	oldDisplayType := operation_setting.GetGeneralSetting().QuotaDisplayType
	common.QuotaPerUnit = 500000
	operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeUSD
	t.Cleanup(func() {
		common.QuotaPerUnit = oldQuotaPerUnit
		operation_setting.GetGeneralSetting().QuotaDisplayType = oldDisplayType
	})

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	maxAmount := decimal.NewFromInt(common.MaxWalletQuota).
		Div(decimal.NewFromFloat(common.QuotaPerUnit)).
		Floor().IntPart()
	ctx.Request = httptest.NewRequest(
		http.MethodPost,
		"/api/user/amount",
		strings.NewReader(fmt.Sprintf(`{"amount":%d}`, maxAmount+1)),
	)
	ctx.Request.Header.Set("Content-Type", "application/json")

	RequestAmount(ctx)

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.JSONEq(t, fmt.Sprintf(`{"message":"error","data":"Top-up amount cannot exceed %d","message_key":"Top-up amount cannot exceed {{max}}","message_params":{"max":%d}}`, maxAmount, maxAmount), recorder.Body.String())
}

func TestRequestAmountRejectsTopUpThatWouldOverflowWallet(t *testing.T) {
	oldQuotaPerUnit := common.QuotaPerUnit
	oldDisplayType := operation_setting.GetGeneralSetting().QuotaDisplayType
	oldDB := model.DB
	common.QuotaPerUnit = 500000
	operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeUSD

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.User{}))
	model.DB = db
	t.Cleanup(func() {
		common.QuotaPerUnit = oldQuotaPerUnit
		operation_setting.GetGeneralSetting().QuotaDisplayType = oldDisplayType
		model.DB = oldDB
		sqlDB, dbErr := db.DB()
		if dbErr == nil {
			require.NoError(t, sqlDB.Close())
		}
	})

	require.NoError(t, model.DB.Create(&model.User{
		Id:       42,
		Username: "topup_capacity_user",
		Quota:    common.MaxWalletQuota - 100_000,
		Status:   common.UserStatusEnabled,
	}).Error)

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Set("id", 42)
	ctx.Request = httptest.NewRequest(
		http.MethodPost,
		"/api/user/amount",
		strings.NewReader(`{"amount":1}`),
	)
	ctx.Request.Header.Set("Content-Type", "application/json")

	RequestAmount(ctx)

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.JSONEq(t, `{"message":"error","data":"Top-up quota limit exceeded","message_key":"Top-up quota limit exceeded"}`, recorder.Body.String())
}

func TestValidateCreditedQuotaRejectsOverflow(t *testing.T) {
	_, err := validateCreditedQuota(decimal.NewFromInt(int64(common.MaxWalletQuota / 2)))
	require.NoError(t, err)
	_, err = validateCreditedQuota(decimal.Zero)
	require.EqualError(t, err, "Top-up quota must be greater than 0")
	_, err = validateCreditedQuota(decimal.NewFromInt(common.MaxWalletQuota + 1))
	require.EqualError(
		t,
		err,
		"Top-up quota exceeds the range the system can represent",
	)
}

func TestStripeCreditedQuotaIncludesGroupRatio(t *testing.T) {
	oldQuotaPerUnit := common.QuotaPerUnit
	oldTopupGroupRatio := common.TopupGroupRatio2JSONString()
	common.QuotaPerUnit = 500000
	require.NoError(t, common.UpdateTopupGroupRatioByJSONString(`{"vip":2}`))
	t.Cleanup(func() {
		common.QuotaPerUnit = oldQuotaPerUnit
		require.NoError(t, common.UpdateTopupGroupRatioByJSONString(oldTopupGroupRatio))
	})

	_, err := validateCreditedQuota(getStripeCreditedQuota(2147, "vip"))
	require.NoError(t, err)
	_, err = validateCreditedQuota(getStripeCreditedQuota(2148, "vip"))
	require.NoError(t, err)
	_, err = validateCreditedQuota(getStripeCreditedQuota(int64(common.MaxWalletQuota), "vip"))
	require.Error(t, err)

	require.NoError(t, common.UpdateTopupGroupRatioByJSONString(`{"free":0}`))
	assert.True(t, decimal.NewFromInt(500000).Equal(getStripeCreditedQuota(1, "free")))
}
