package operation_setting

import "github.com/QuantumNous/new-api/setting/config"

// The invoice kind and fee are one option so orders never see half an update.
// FeeBPS is the surcharge in basis points, independent of statutory VAT.
type EpayInvoiceTerms struct {
	Kind   string `json:"kind"`
	FeeBPS int    `json:"fee_bps"`
}

func (t EpayInvoiceTerms) Valid() bool {
	return (t.Kind == "ordinary" || t.Kind == "special") && t.FeeBPS >= 0 && t.FeeBPS <= 10000
}

type PaymentSetting struct {
	EpayInvoiceNotice string           `json:"epay_invoice_notice"`
	EpayInvoiceTerms  EpayInvoiceTerms `json:"epay_invoice_terms"`
	// Separate keys prevent legacy RMB thresholds from being treated as USD.
	EpayPresets       []int64         `json:"epay_usd_presets"`
	EpayDisplayGroups []string        `json:"epay_display_groups"`
	EpayTiered        bool            `json:"epay_usd_tiered"`
	EpayTiers         map[int]float64 `json:"epay_usd_tiers"`
	EpayInvoice       bool            `json:"epay_invoice"`
	AmountOptions     []int           `json:"amount_options"`
	AmountDiscount    map[int]float64 `json:"amount_discount"` // 充值金额对应的折扣，例如 100 元 0.9 表示 100 元充值享受 9 折优惠

	ComplianceConfirmed    bool   `json:"compliance_confirmed"`
	ComplianceTermsVersion string `json:"compliance_terms_version"`
	ComplianceConfirmedAt  int64  `json:"compliance_confirmed_at"`
	ComplianceConfirmedBy  int    `json:"compliance_confirmed_by"`
	ComplianceConfirmedIP  string `json:"compliance_confirmed_ip"`
}

const CurrentComplianceTermsVersion = "v1"

// 默认配置
var paymentSetting = PaymentSetting{
	EpayDisplayGroups: []string{},
	EpayInvoiceTerms:  EpayInvoiceTerms{Kind: "ordinary", FeeBPS: 100},
	EpayTiers:         map[int]float64{7: 0.16, 72: 0.14, 250: 0.12, 9091: 0.11, 20000: 0.10},
	EpayPresets:       []int64{10, 30, 100, 500, 1000, 2000, 10000, 20000},
	AmountOptions:     []int{10, 20, 50, 100, 200, 500},
	AmountDiscount:    map[int]float64{},
}

func init() {
	// 注册到全局配置管理器
	config.GlobalConfig.Register("payment_setting", &paymentSetting)
}

func GetPaymentSetting() *PaymentSetting {
	return &paymentSetting
}

func IsPaymentComplianceConfirmed() bool {
	return paymentSetting.ComplianceConfirmed &&
		paymentSetting.ComplianceTermsVersion == CurrentComplianceTermsVersion
}
