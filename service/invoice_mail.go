package service

import (
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"fmt"
	"html"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/i18n"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

//go:embed invoice-logo.png
var InvoiceLogo []byte

type InvoicePreview struct {
	To       string          `json:"to"`
	CC       string          `json:"cc"`
	Subject  string          `json:"subject"`
	HTML     string          `json:"html"`
	Revision string          `json:"revision"`
	Delivery InvoiceDelivery `json:"delivery"`
}

func NewInvoicePreview(order string, paid float64, inv EpayInvoice, cc string, d InvoiceDelivery) InvoicePreview {
	cc = strings.TrimSpace(cc)
	if strings.EqualFold(inv.Email, cc) {
		cc = ""
	}
	t := func(key string) string { return i18n.Translate(i18n.LangZhCN, key) }
	amount := message.NewPrinter(language.English).Sprintf("¥%.2f", paid)
	subject := fmt.Sprintf("Zpika %s（%s）｜%s", t(i18n.MsgInvoiceSubject), amount, inv.Company)
	date := time.Now().In(time.FixedZone("CST", 8*3600)).Format("2006-01-02")
	body := fmt.Sprintf(`<div style="max-width:560px;margin:auto;padding:20px;color:#23262d;font:14px/1.8 Arial,sans-serif">
<div style="font-size:18px;font-weight:bold"><img src="cid:invoice-logo" width="40" height="40" alt="" style="vertical-align:middle"> Zpika</div>
<p>%s</p>
<div style="background:#f5f6f8;border-radius:10px;padding:14px 18px;overflow-wrap:anywhere">
%s　<strong>%s</strong><br>%s　%s<br>%s　<strong>%s</strong><br>%s　PDF</div>
<p>%s</p><div style="color:#626978">Zpika %s<br>%s</div></div>`,
		t(i18n.MsgInvoiceIntro), t(i18n.MsgInvoiceCompany), html.EscapeString(inv.Company), t(i18n.MsgInvoiceTaxID), html.EscapeString(inv.TaxID), t(i18n.MsgInvoiceTotal), amount, t(i18n.MsgInvoiceFormat), t(i18n.MsgInvoiceClosing), t(i18n.MsgInvoiceTeam), date)
	p := InvoicePreview{To: inv.Email, CC: cc, Subject: subject, HTML: body, Delivery: d}
	// Bind confirmation to the exact server-side recipients, file and attempt.
	p.Revision = fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%s|%#v", order, p)))
	return p
}

func (p InvoicePreview) ForBrowser() InvoicePreview {
	p.HTML = strings.Replace(p.HTML, "cid:invoice-logo", "data:image/png;base64,"+base64.StdEncoding.EncodeToString(InvoiceLogo), 1)
	return p
}
