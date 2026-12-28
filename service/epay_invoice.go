package service

import (
	"errors"
	"net/mail"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
)

// Only the merchant order number travels through Epay. The prefix lets staff
// find invoice requests even if the separate private volume is unavailable.
const InvoiceOrderPrefix = "INV"

var invoiceOrder = regexp.MustCompile("^" + InvoiceOrderPrefix + "USR[0-9]+NO[A-Za-z0-9]{1,64}$")
var taxpayerID = regexp.MustCompile("^[A-Z0-9]{15,20}$")

type EpayInvoice struct {
	Terms   *operation_setting.EpayInvoiceTerms `json:"terms"`
	FeeRMB  string                              `json:"fee_rmb,omitempty"`
	Company string                              `json:"company"`
	TaxID   string                              `json:"tax_id"`
	Email   string                              `json:"email"`
}

func (i *EpayInvoice) Normalize() bool {
	i.Email = strings.TrimSpace(i.Email)
	if len(i.Email) > 254 {
		return false
	}
	address, err := mail.ParseAddress(i.Email)
	_, domain, _ := strings.Cut(i.Email, "@")
	return err == nil && address.Address == i.Email && strings.Contains(domain, ".") && i.normalizeTaxDetails()
}

func (i *EpayInvoice) normalizeTaxDetails() bool {
	i.Company = strings.TrimSpace(i.Company)
	i.TaxID = strings.ToUpper(strings.TrimSpace(i.TaxID))
	return i.Company != "" && utf8.RuneCountInString(i.Company) <= 128 &&
		strings.IndexFunc(i.Company, unicode.IsControl) < 0 && taxpayerID.MatchString(i.TaxID)
}

func invoicePath(order string) (string, error) {
	if !invoiceOrder.MatchString(order) {
		return "", errors.New("invalid invoice order")
	}
	return filepath.Join(common.GetEnvOrDefaultString("EPAY_INVOICE_DIR", "epay-invoices"), order+".json"), nil
}

// Publish a complete, private file before handing out signed payment parameters.
// An order number collision must never overwrite another customer's details.
func SaveEpayInvoice(order string, invoice EpayInvoice) error {
	path, err := invoicePath(order)
	if err != nil {
		return err
	}
	if !invoice.Normalize() || invoice.Terms == nil || !invoice.Terms.Valid() {
		return errors.New("invalid invoice details")
	}
	data, err := common.Marshal(invoice)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".invoice-")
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
	return os.Link(f.Name(), path)
}

func LoadEpayInvoice(order string) (*EpayInvoice, error) {
	path, err := invoicePath(order)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var invoice EpayInvoice
	// Earlier invoice files contained only a company name and tax ID.
	if common.Unmarshal(data, &invoice) != nil || !invoice.normalizeTaxDetails() {
		return nil, errors.New("invalid invoice file")
	}
	if invoice.Terms == nil {
		// Pre-configuration orders always used the original 1% ordinary invoice.
		invoice.Terms = &operation_setting.EpayInvoiceTerms{Kind: "ordinary", FeeBPS: 100}
	}
	if !invoice.Terms.Valid() {
		return nil, errors.New("invalid invoice terms")
	}
	return &invoice, nil
}
