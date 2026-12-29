package service

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
)

const MaxInvoicePDF = 5 << 20
const invoiceSweepInterval = 15 * time.Minute

// Reserve one sweep interval so a running node can unlink the file within 30 days.
const invoiceLifetime = 30*24*time.Hour - invoiceSweepInterval

type InvoiceDelivery struct {
	Status    string `json:"status"`
	SentAt    int64  `json:"sent_at,omitempty"`
	ExpiresAt int64  `json:"expires_at"`
	Attempt   int    `json:"attempt"`
	Digest    string `json:"digest"`
}

func (d InvoiceDelivery) NeedsResend() bool {
	return d.SentAt > 0 || d.Status == "uncertain"
}

func LoadInvoiceDelivery(order string) (*InvoiceDelivery, error) {
	path, err := invoicePath(order)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(strings.TrimSuffix(path, ".json") + ".delivery.json")
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var d InvoiceDelivery
	if common.Unmarshal(data, &d) != nil || d.Digest == "" || d.ExpiresAt <= 0 || d.Status == "" {
		return nil, errors.New("invalid invoice delivery")
	}
	if d.ExpiresAt <= time.Now().Unix() {
		d.Status = "expired"
	}
	return &d, nil
}

func (d InvoiceDelivery) Save(order string) error {
	path, err := invoicePath(order)
	if err != nil {
		return err
	}
	data, err := common.Marshal(d)
	if err != nil {
		return err
	}
	return replaceInvoiceFile(strings.TrimSuffix(path, ".json")+".delivery.json", data)
}

func replaceInvoiceFile(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".delivery-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

var pdfHeader = regexp.MustCompile(`^%PDF-(1\.[0-7]|2\.0)[\r\n]`)
var pdfTrailer = regexp.MustCompile(`startxref\s+[0-9]+\s+%%EOF\s*$`)
var pdfActions = regexp.MustCompile(`/(JavaScript|JS|Launch|EmbeddedFile|RichMedia|XFA)\b`)

// Basic format checks only. Never render the file as HTML or use a supplied filename.
func ValidInvoicePDF(pdf []byte) bool {
	return len(pdf) <= MaxInvoicePDF && pdfHeader.Match(pdf) && pdfTrailer.Match(pdf) && bytes.Contains(pdf, []byte(" obj")) && !pdfActions.Match(pdf)
}

func StoreInvoicePDF(order string, pdf []byte) error {
	path, err := invoicePath(order)
	if err != nil {
		return err
	}
	if !ValidInvoicePDF(pdf) {
		return errors.New("invalid invoice PDF")
	}
	current, err := LoadInvoiceDelivery(order)
	if err != nil {
		return err
	}
	if current != nil && (current.NeedsResend() || current.Status == "expired") {
		return errors.New("invoice is locked")
	}
	d := InvoiceDelivery{Status: "uploaded", ExpiresAt: time.Now().Add(invoiceLifetime).Unix(), Digest: fmt.Sprintf("%x", sha256.Sum256(pdf))}
	if current != nil {
		d.Attempt = current.Attempt + 1
		d.ExpiresAt = current.ExpiresAt
	}
	if err = replaceInvoiceFile(strings.TrimSuffix(path, ".json")+".pdf", pdf); err != nil {
		return err
	}
	return d.Save(order)
}

func (d InvoiceDelivery) ReadPDF(order string) ([]byte, error) {
	path, err := invoicePath(order)
	if err != nil {
		return nil, err
	}
	if d.ExpiresAt <= time.Now().Unix() {
		return nil, errors.New("invoice expired")
	}
	pdf, err := os.ReadFile(strings.TrimSuffix(path, ".json") + ".pdf")
	if err != nil {
		return nil, err
	}
	if fmt.Sprintf("%x", sha256.Sum256(pdf)) != d.Digest {
		return nil, errors.New("invoice mismatch")
	}
	return pdf, nil
}

// Only remove our PDFs and orphaned staging files. Preserve the original
// application and the delivery receipt, which contains no attachment.
func PurgeInvoicePDFs(now time.Time) error {
	dir := common.GetEnvOrDefaultString("EPAY_INVOICE_DIR", "epay-invoices")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var failure error
	for _, entry := range entries {
		name := entry.Name()
		order, ok := strings.CutSuffix(name, ".pdf")
		draft := strings.HasPrefix(name, ".delivery-")
		if !entry.Type().IsRegular() || (!draft && (!ok || !invoiceOrder.MatchString(order))) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		deadline := info.ModTime().Add(invoiceLifetime)
		if draft {
			deadline = info.ModTime().Add(time.Hour)
		} else if d, _ := LoadInvoiceDelivery(order); d != nil {
			deadline = time.Unix(d.ExpiresAt, 0)
		}
		if !now.Before(deadline) {
			if err = os.Remove(filepath.Join(dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
				failure = err
			}
		}
	}
	return failure
}

func StartInvoiceRetention() func() {
	stop := make(chan struct{})
	go func() {
		ticker := time.NewTicker(invoiceSweepInterval)
		defer ticker.Stop()
		for {
			if PurgeInvoicePDFs(time.Now()) != nil {
				common.SysError(common.LogText("Invoice PDF cleanup failed"))
			}
			select {
			case <-stop:
				return
			case <-ticker.C:
			}
		}
	}()
	return func() { close(stop) }
}
