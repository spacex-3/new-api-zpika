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
	"github.com/QuantumNous/new-api/setting/operation_setting"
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
	assert.Equal(t, "20.00", epayAmount(20, "default", false))
	assert.Equal(t, int64(10), getMinTopup())
	settings.EpayTiered = true
	settings.EpayInvoice = true
	require.NoError(t, db.Create(&model.User{Id: 42, Username: "epay_user", Group: "default", Quota: 0, Status: common.UserStatusEnabled}).Error)
	for amount, expected := range map[int64]string{1: "0.16", 9: "1.44", 10: "1.40", 20: "2.80", 29: "4.06", 30: "3.60", 999: "119.88", 1000: "110.00", 1999: "219.89", 2000: "200.00", 2001: "200.10"} {
		assert.Equal(t, expected, epayAmount(amount, "default", false))
	}
	assert.Equal(t, "0.16", epayAmount(1, "default", true))
	assert.Equal(t, "226.75", epayAmount(2245, "default", true))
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
	assert.Contains(t, info, `"min_topup":1`)
	assert.Contains(t, info, `"amount_options":[10,30,1000,2000]`)
	assert.NotContains(t, info, "预设档次")
	assert.Contains(t, request(RequestAmount, `{"amount":20}`), `"data":"2.80"`)
	const body = `{"amount":20,"payment_method":"alipay","expected_money":"2.83","invoice":{"company":"Example Inc","tax_id":"123456789012345ABC"}}`
	for _, invalid := range []string{strings.Replace(body, "Example Inc", " ", 1), strings.Replace(body, "123456789012345ABC", "!", 1), strings.Replace(body, "2.83", "2.80", 1), strings.Replace(body, "20,", "0,", 1)} {
		assert.Contains(t, request(RequestEpay, invalid), `"message":"error"`)
	}
	settings.EpayInvoice = false
	assert.Contains(t, request(RequestEpay, body), `"message":"error"`)
	settings.EpayInvoice = true
	res := request(RequestEpay, body)
	assert.NotContains(t, res, "Example Inc")
	assert.NotContains(t, res, "123456789012345ABC")
	var result struct {
		Data map[string]string `json:"data"`
	}
	require.NoError(t, common.UnmarshalJsonStr(res, &result))
	require.Equal(t, "2.83", result.Data["money"], res)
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
	assert.Equal(t, "fail", callback("2.80"))
	require.Equal(t, "success", callback("2.83"))
	require.Equal(t, "success", callback("2.83"))
	var user model.User
	require.NoError(t, db.First(&user, 42).Error)
	assert.Equal(t, 20*common.QuotaPerUnit, float64(user.Quota))
	assert.Contains(t, request(GetAllTopUps, ""), "123456789012345ABC")
	assert.NotContains(t, request(GetUserTopUps, ""), "123456789012345ABC")
	assert.False(t, validEpayTiers(map[int]float64{10: 0.1}))
	assert.False(t, validEpayTiers(map[int]float64{1: 1, 10: 0}))
	assert.False(t, validEpayTiers(map[int]float64{1: 1.01}))
	settings.EpayTiers = map[int]float64{1: 0.5, 5: 0.4}
	assert.Equal(t, "2.80", epayAmount(7, "default", false))
	previousRatios := common.TopupGroupRatio2JSONString()
	t.Cleanup(func() { require.NoError(t, common.UpdateTopupGroupRatioByJSONString(previousRatios)) })
	require.NoError(t, common.UpdateTopupGroupRatioByJSONString(`{"default":1.25}`))
	operation_setting.Price = 2
	assert.Equal(t, "7.07", epayAmount(7, "default", true))
	t.Setenv("EPAY_INVOICE_DIR", "/dev/null/unwritable")
	assert.Contains(t, request(RequestEpay, strings.Replace(body, "2.83", "20.20", 1)), `"message":"error"`)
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
