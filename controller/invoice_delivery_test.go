package controller

import (
	"bytes"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestInvoiceDelivery(t *testing.T) {
	require.NoError(t, i18n.Init())
	db := setupManageUserTestDB(t)
	t.Setenv("EPAY_INVOICE_DIR", t.TempDir())
	user := model.User{Id: 45, Username: "invoice-user", Email: "owner@example.org", Status: common.UserStatusEnabled}
	require.NoError(t, db.Create(&user).Error)
	order := model.TopUp{UserId: user.Id, Money: 2000, Amount: 20000, TradeNo: "INVUSR45NOsample", PaymentProvider: model.PaymentProviderEpay, Status: common.TopUpStatusPending, CreateTime: time.Now().Unix()}
	require.NoError(t, db.Create(&order).Error)
	inv := service.EpayInvoice{Company: "Test <script> Ltd", TaxID: "123456789012345ABC", Email: "finance@example.org", Terms: &operation_setting.EpayInvoiceTerms{Kind: "ordinary", FeeBPS: 0}}
	require.NoError(t, service.SaveEpayInvoice(order.TradeNo, inv))
	const admin = 100
	call := func(id int, handler gin.HandlerFunc, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", "/", strings.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/pdf")
		c.Params = gin.Params{{Key: "id", Value: fmt.Sprint(order.Id)}}
		c.Set("id", id)
		c.Set("role", common.RoleCommonUser)
		if id == admin {
			c.Set("role", common.RoleAdminUser)
		}
		handler(c)
		return w
	}
	const pdf = "%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\nxref\n0 1\n0000000000 65535 f\ntrailer\n<< /Root 1 0 R >>\nstartxref\n45\n%%EOF\n"
	require.NotContains(t, call(admin, UploadInvoicePDF, pdf).Body.String(), `"success":true`)
	require.NoError(t, db.Model(&order).Update("status", common.TopUpStatusSuccess).Error)
	for _, bad := range []string{"%PDF-invalid", "<html>", strings.Repeat("X", 5<<20+1)} {
		require.NotContains(t, call(admin, UploadInvoicePDF, bad).Body.String(), `"success":true`)
	}
	require.NotContains(t, call(user.Id, UploadInvoicePDF, pdf).Body.String(), `"success":true`)
	require.Contains(t, call(admin, UploadInvoicePDF, pdf).Body.String(), `"success":true`)
	require.False(t, bytes.Contains(call(user.Id, DownloadInvoicePDF, "").Body.Bytes(), []byte("%PDF")))
	require.Equal(t, pdf, call(admin, DownloadInvoicePDF, "").Body.String())
	require.NotContains(t, call(user.Id, PreviewInvoice, "").Body.String(), inv.Email)
	preview := func() service.InvoicePreview {
		var reply struct {
			Data service.InvoicePreview `json:"data"`
		}
		require.NoError(t, common.Unmarshal(call(admin, PreviewInvoice, "").Body.Bytes(), &reply))
		require.NotEmpty(t, reply.Data.Revision)
		return reply.Data
	}
	first := preview()
	require.Equal(t, inv.Email, first.To)
	require.Equal(t, user.Email, first.CC)
	require.NotContains(t, first.HTML, "<script>")
	require.Contains(t, first.Subject, "2,000.00")
	n := 0
	send := func(rev string, retry bool, result string) string {
		return call(admin, func(c *gin.Context) {
			sendInvoice(c, func(m common.InvoiceMail) string {
				n++
				require.Equal(t, pdf, string(m.PDF))
				require.Empty(t, m.CC)
				return result
			})
		}, fmt.Sprintf(`{"revision":%q,"resend":%t}`, rev, retry)).Body.String()
	}
	require.NoError(t, db.Model(&user).Update("email", strings.ToUpper(inv.Email)).Error)
	require.NotContains(t, send(first.Revision, false, "sent"), `"success":true`)
	require.Zero(t, n)
	next := preview()
	require.Empty(t, next.CC)
	require.Contains(t, send(next.Revision, false, "failed"), "failed")
	require.NotContains(t, call(user.Id, DownloadInvoicePDF, "").Body.String(), "%PDF")
	after := preview()
	require.Contains(t, send(after.Revision, false, "sent"), "sent")
	require.NotContains(t, send(after.Revision, false, "sent"), `"success":true`)
	require.NotContains(t, send(preview().Revision, false, "sent"), `"success":true`)
	require.Equal(t, 2, n)
	require.Equal(t, pdf, call(user.Id, DownloadInvoicePDF, "").Body.String())
	require.NotContains(t, call(46, DownloadInvoicePDF, "").Body.String(), "%PDF")
	self := call(user.Id, GetUserTopUps, "").Body.String()
	require.Contains(t, self, `"invoice_ready":true`)
	require.NotContains(t, self, inv.Email)
	require.NotContains(t, call(admin, UploadInvoicePDF, pdf).Body.String(), `"success":true`)
	require.Contains(t, send(preview().Revision, true, "uncertain"), "uncertain")
	require.Equal(t, 3, n)
	require.Equal(t, pdf, call(user.Id, DownloadInvoicePDF, "").Body.String())
	last := preview()
	require.Equal(t, first.Delivery.ExpiresAt, last.Delivery.ExpiresAt)
	require.NoError(t, service.PurgeInvoicePDFs(time.Unix(last.Delivery.ExpiresAt-1, 0)))
	require.Equal(t, pdf, call(user.Id, DownloadInvoicePDF, "").Body.String())
	require.NoError(t, db.Model(&order).Update("status", common.TopUpStatusExpired).Error)
	require.NotContains(t, call(user.Id, DownloadInvoicePDF, "").Body.String(), "%PDF")
	require.NoError(t, db.Model(&order).Update("status", common.TopUpStatusSuccess).Error)
	expired := last.Delivery
	expired.ExpiresAt = time.Now().Unix() - 1
	require.NoError(t, expired.Save(order.TradeNo))
	require.NotContains(t, call(user.Id, DownloadInvoicePDF, "").Body.String(), "%PDF")
	require.NotContains(t, call(user.Id, GetUserTopUps, "").Body.String(), "invoice_ready")
	require.NotContains(t, send(last.Revision, true, "sent"), `"success":true`)
	require.Equal(t, 3, n)
	require.NoError(t, service.PurgeInvoicePDFs(time.Now()))
	_, err := last.Delivery.ReadPDF(order.TradeNo)
	require.ErrorIs(t, err, os.ErrNotExist)
	_, err = service.LoadEpayInvoice(order.TradeNo)
	require.NoError(t, err)
}
