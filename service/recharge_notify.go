package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/bytedance/gopkg/util/gopool"
	"github.com/shopspring/decimal"
)

type rechargeNotice struct {
	InvoiceTerms         *operation_setting.EpayInvoiceTerms
	InvoiceOrder         string
	TopUpID              int
	CustomerID           int
	CustomerName         string
	Email                string
	PaidRMB              float64
	AddedQuota           int
	RemainingQuota       int
	CumulativePaidRMB    float64
	TodayPaidRMB         string
	CustomerTodayPaidRMB string
	Date                 string
	PaymentProvider      string
}

func loadRechargeNotice(tradeNo string) (*rechargeNotice, error) {
	var topUp model.TopUp
	if err := model.DB.Where("trade_no = ?", tradeNo).First(&topUp).Error; err != nil {
		return nil, err
	}
	if topUp.Status != common.TopUpStatusSuccess || topUp.Amount <= 0 {
		return nil, errors.New("top-up is not a completed wallet recharge")
	}

	var addedQuota int
	var err error
	switch topUp.PaymentProvider {
	case model.PaymentProviderAdmin, model.PaymentProviderCreem:
		addedQuota, err = common.WalletQuotaFromDecimalStrict(decimal.NewFromInt(topUp.Amount))
	case model.PaymentProviderStripe:
		addedQuota, err = common.WalletQuotaFromDecimalStrict(
			decimal.NewFromFloat(topUp.Money).Mul(decimal.NewFromFloat(common.QuotaPerUnit)),
		)
	default:
		addedQuota, err = common.WalletQuotaFromDecimalStrict(
			decimal.NewFromInt(topUp.Amount).Mul(decimal.NewFromFloat(common.QuotaPerUnit)),
		)
	}
	if err != nil || addedQuota <= 0 {
		return nil, model.ErrInvalidTopUpQuota
	}

	var user model.User
	if err := model.DB.Select("id", "username", "display_name", "email", "quota").First(&user, topUp.UserId).Error; err != nil {
		return nil, err
	}
	name := strings.TrimSpace(user.DisplayName)
	if name == "" {
		name = user.Username
	}
	email := strings.TrimSpace(user.Email)
	if email == "" {
		email = "-"
	}

	var cumulativePaidRMB float64
	if err := model.DB.Model(&model.TopUp{}).
		Where("user_id = ? AND status = ? AND amount > 0", user.Id, common.TopUpStatusSuccess).
		Select("COALESCE(SUM(money), 0)").Scan(&cumulativePaidRMB).Error; err != nil {
		return nil, err
	}

	var invoiceOrderNo string
	var terms *operation_setting.EpayInvoiceTerms
	if topUp.PaymentProvider == model.PaymentProviderEpay && invoiceOrder.MatchString(tradeNo) {
		invoiceOrderNo = tradeNo
		if invoice, err := LoadEpayInvoice(tradeNo); err == nil {
			terms = invoice.Terms
		}
	}
	return &rechargeNotice{
		InvoiceTerms: terms,
		InvoiceOrder: invoiceOrderNo,
		TopUpID:      topUp.Id, CustomerID: user.Id, CustomerName: name, Email: email,
		PaidRMB: topUp.Money, AddedQuota: addedQuota, RemainingQuota: user.Quota,
		CumulativePaidRMB: cumulativePaidRMB,
		TodayPaidRMB:      "-", CustomerTodayPaidRMB: "-", PaymentProvider: topUp.PaymentProvider,
	}, nil
}

// Use fixed UTC+8 boundaries: independent of host/SQL timezone and tzdata.
// The aggregate runs only when a recharge template uses it, never per LLM request.
func loadDailyRechargeTotals(notice *rechargeNotice, now time.Time) error {
	beijing := now.In(time.FixedZone("Asia/Shanghai", 8*60*60))
	start := time.Date(beijing.Year(), beijing.Month(), beijing.Day(), 0, 0, 0, 0, beijing.Location())
	notice.Date = start.Format("2006-01-02")
	var totals struct {
		Site     float64
		Customer float64
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := model.DB.WithContext(ctx).Model(&model.TopUp{}).
		Where("status = ? AND amount > 0 AND complete_time >= ? AND complete_time < ?", common.TopUpStatusSuccess, start.Unix(), start.AddDate(0, 0, 1).Unix()).
		Select("COALESCE(SUM(money), 0) AS site, COALESCE(SUM(CASE WHEN user_id = ? THEN money ELSE 0 END), 0) AS customer", notice.CustomerID).
		Scan(&totals).Error; err != nil {
		return err
	}
	notice.TodayPaidRMB = fmt.Sprintf("%.2f", totals.Site)
	notice.CustomerTodayPaidRMB = fmt.Sprintf("%.2f", totals.Customer)
	return nil
}

func renderRechargeNotice(lang string, notice *rechargeNotice) (string, string) {
	return renderConfiguredRechargeNotice(lang, notice, setting.GetBarkNotifications().Recharge)
}

func renderConfiguredRechargeNotice(lang string, notice *rechargeNotice, template setting.BarkEventTemplate) (string, string) {
	values := map[string]any{
		"Name": notice.CustomerName, "ID": notice.CustomerID, "Email": notice.Email,
		"PaidRMB":           fmt.Sprintf("%.2f", notice.PaidRMB),
		"AddedBalance":      logger.FormatQuota(notice.AddedQuota),
		"RemainingBalance":  logger.FormatQuota(notice.RemainingQuota),
		"CumulativePaidRMB": fmt.Sprintf("%.2f", notice.CumulativePaidRMB),
		"TodayPaidRMB":      notice.TodayPaidRMB, "CustomerTodayPaidRMB": notice.CustomerTodayPaidRMB,
		"Date": notice.Date, "OrderID": notice.TopUpID, "PaymentProvider": notice.PaymentProvider,
	}
	title := setting.RenderBarkTemplate(template.Title, i18n.Translate(lang, i18n.MsgNotifyRechargeSubject, values), values)
	body := setting.RenderBarkTemplate(template.Body, i18n.Translate(lang, i18n.MsgNotifyRechargeContent, values), values)
	if notice.InvoiceOrder != "" {
		label := i18n.Translate(lang, i18n.MsgNotifyRechargeInvoice)
		if terms := notice.InvoiceTerms; terms != nil {
			key := i18n.MsgNotifyInvoiceOrdinary
			if terms.Kind == "special" {
				key = i18n.MsgNotifyInvoiceSpecial
			}
			label = i18n.Translate(lang, key, map[string]any{"Rate": decimal.New(int64(terms.FeeBPS), -2).String()})
		}
		title = label + " · " + title
		body += "\n" + label + " · " + notice.InvoiceOrder
	}
	return title, body
}

// QueueRechargeNotification snapshots committed recharge data before returning
// to the payment callback, then sends Bark without delaying its response.
func QueueRechargeNotification(tradeNo string) {
	template := setting.GetBarkNotifications().Recharge
	if !template.Enabled {
		return
	}
	now := time.Now()
	notice, err := loadRechargeNotice(tradeNo)
	if err != nil {
		common.SysLog(common.LogText("failed to load recharge notification for order %s: %s", tradeNo, err.Error()))
		return
	}
	notice.Date = now.In(time.FixedZone("Asia/Shanghai", 8*60*60)).Format("2006-01-02")
	gopool.Go(func() {
		if template.NeedsDailyRechargeTotal() {
			if err := loadDailyRechargeTotals(notice, now); err != nil {
				common.SysLog(common.LogText("failed to load daily recharge total: %s", err.Error()))
			}
		}
		notifyType := fmt.Sprintf("recharge_%d", notice.TopUpID)
		sentCount := notifyAdmins(notifyType, func(_ int, setting dto.UserSetting) bool {
			return setting.NotifyType == dto.NotifyTypeBark
		}, func(lang string) (string, string) {
			return renderConfiguredRechargeNotice(lang, notice, template)
		}, true)
		common.SysLog(common.LogText("recharge notifications sent: %d", sentCount))
	})
}
