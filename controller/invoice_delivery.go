package controller

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

func paidInvoiceOrder(order *model.TopUp) bool {
	return order != nil && order.Status == common.TopUpStatusSuccess && order.PaymentProvider == model.PaymentProviderEpay &&
		strings.HasPrefix(order.TradeNo, service.InvoiceOrderPrefix+"USR"+strconv.Itoa(order.UserId)+"NO")
}

func invoiceOrderFor(c *gin.Context, allowOwner bool) (*model.TopUp, *service.EpayInvoice) {
	id, err := strconv.Atoi(c.Param("id"))
	if err == nil && id > 0 && c.GetInt("id") > 0 {
		order := model.GetTopUpById(id)
		if paidInvoiceOrder(order) && (c.GetInt("role") >= common.RoleAdminUser || (allowOwner && c.GetInt("id") == order.UserId)) {
			inv, err := service.LoadEpayInvoice(order.TradeNo)
			if err == nil && inv.Normalize() {
				return order, inv
			}
		}
	}
	c.AbortWithStatus(http.StatusNotFound)
	return nil, nil
}

func UploadInvoicePDF(c *gin.Context) {
	order, _ := invoiceOrderFor(c, false)
	if order == nil {
		return
	}
	pdf, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, service.MaxInvoicePDF))
	if err != nil || c.ContentType() != "application/pdf" || !service.ValidInvoicePDF(pdf) {
		common.ApiErrorT(c, "Choose a valid PDF up to 5 MB")
		return
	}
	LockOrder("invoice:" + order.TradeNo)
	defer UnlockOrder("invoice:" + order.TradeNo)
	if service.StoreInvoicePDF(order.TradeNo, pdf) != nil {
		common.ApiErrorT(c, "Invoice PDF unavailable. Refresh the order.")
		return
	}
	common.ApiSuccess(c, nil)
}

func DownloadInvoicePDF(c *gin.Context) {
	order, _ := invoiceOrderFor(c, true)
	if order == nil {
		return
	}
	d, err := service.LoadInvoiceDelivery(order.TradeNo)
	if err != nil || d == nil || (d.SentAt == 0 && c.GetInt("role") < common.RoleAdminUser) || (c.Query("digest") != "" && c.Query("digest") != d.Digest) {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	pdf, err := d.ReadPDF(order.TradeNo)
	if err != nil {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="invoice-%d.pdf"`, order.Id))
	c.Data(http.StatusOK, "application/pdf", pdf)
}

func invoiceMessage(c *gin.Context, order *model.TopUp, inv *service.EpayInvoice) (*service.InvoicePreview, []byte) {
	d, err := service.LoadInvoiceDelivery(order.TradeNo)
	if err == nil && d != nil {
		pdf, err := d.ReadPDF(order.TradeNo)
		if err == nil {
			cc, err := model.GetUserEmail(order.UserId)
			if err == nil && (strings.TrimSpace(cc) == "" || common.ValidInvoiceMailbox(strings.TrimSpace(cc))) {
				p := service.NewInvoicePreview(order.TradeNo, order.Money, *inv, cc, *d)
				return &p, pdf
			}
		}
	}
	common.ApiErrorT(c, "Invoice PDF unavailable. Refresh the order.")
	return nil, nil
}

func PreviewInvoice(c *gin.Context) {
	order, inv := invoiceOrderFor(c, false)
	if order == nil {
		return
	}
	p, _ := invoiceMessage(c, order, inv)
	if p != nil {
		common.ApiSuccess(c, p.ForBrowser())
	}
}

func SendInvoice(c *gin.Context) { sendInvoice(c, common.SendInvoiceMail) }

func sendInvoice(c *gin.Context, send func(common.InvoiceMail) string) {
	order, inv := invoiceOrderFor(c, false)
	if order == nil {
		return
	}
	var req struct {
		Revision string `json:"revision"`
		Resend   bool   `json:"resend"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1024)
	if c.ShouldBindJSON(&req) != nil || req.Revision == "" {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	LockOrder("invoice:" + order.TradeNo)
	defer UnlockOrder("invoice:" + order.TradeNo)
	p, pdf := invoiceMessage(c, order, inv)
	if p == nil {
		return
	}
	d := p.Delivery
	if p.Revision != req.Revision || d.NeedsResend() != req.Resend {
		common.ApiErrorT(c, "Invoice changed. Preview it again.")
		return
	}
	// Consume the confirmation before SMTP/HTTP. A crash or lost response must
	// require explicit review and resend, even when no receipt can be written.
	d.Attempt++
	d.Status = "uncertain"
	if d.Save(order.TradeNo) != nil {
		common.ApiErrorT(c, "Invoice PDF unavailable. Refresh the order.")
		return
	}
	result := send(common.InvoiceMail{To: p.To, CC: p.CC, Subject: p.Subject, HTML: p.HTML, PDF: pdf, Logo: service.InvoiceLogo})
	if result == "sent" {
		d.SentAt = time.Now().Unix()
		d.Status = result
	} else if result == "failed" && p.Delivery.Status != "uncertain" {
		d.Status = result
	}
	if d.Save(order.TradeNo) != nil {
		d.Status = "uncertain"
	}
	common.ApiSuccess(c, d)
}
