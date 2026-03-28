package invoice

import (
	"bytes"
	"fmt"
	"math"

	"github.com/signintech/gopdf"
	goqrcode "github.com/skip2/go-qrcode"
)

// OwnerInfo holds seller details needed for the PDF.
type OwnerInfo struct {
	BusinessName string
	Address      string
	GSTIN        string
	Phone        string
	BankName     string
	AccountNo    string
	IFSC         string
}

// CustomerInfo holds buyer details needed for the PDF.
type CustomerInfo struct {
	Name    string
	Phone   string
	Address string
	GSTIN   string
}

// PDFGenerator creates GST-compliant invoice PDFs.
type PDFGenerator struct{}

func NewPDFGenerator() *PDFGenerator {
	return &PDFGenerator{}
}

// Generate creates a PDF for the given invoice and returns the raw bytes.
func (g *PDFGenerator) Generate(inv *Invoice, owner OwnerInfo, customer CustomerInfo) ([]byte, error) {
	pdf := &gopdf.GoPdf{}
	pdf.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4}) // 595.28 x 841.89
	pdf.AddPage()

	// Use built-in Helvetica
	if err := pdf.AddTTFFont("helvetica", "/usr/share/fonts/TTF/DejaVuSans.ttf"); err != nil {
		// Fallback: try common Alpine/Docker font paths
		if err2 := pdf.AddTTFFont("helvetica", "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"); err2 != nil {
			return nil, fmt.Errorf("loading font: %w (also tried: %v)", err2, err)
		}
	}

	pageW := 595.28
	margin := 40.0
	contentW := pageW - 2*margin

	// --- Header ---
	pdf.SetFont("helvetica", "", 18)
	pdf.SetX(margin)
	pdf.SetY(margin)
	pdf.Cell(nil, owner.BusinessName)

	pdf.SetFont("helvetica", "", 9)
	y := margin + 25
	pdf.SetX(margin)
	pdf.SetY(y)
	if owner.Address != "" {
		pdf.Cell(nil, owner.Address)
		y += 14
	}
	if owner.GSTIN != "" {
		pdf.SetX(margin)
		pdf.SetY(y)
		pdf.Cell(nil, fmt.Sprintf("GSTIN: %s", owner.GSTIN))
		y += 14
	}
	if owner.Phone != "" {
		pdf.SetX(margin)
		pdf.SetY(y)
		pdf.Cell(nil, fmt.Sprintf("Phone: %s", owner.Phone))
		y += 14
	}

	// --- TAX INVOICE title ---
	y += 10
	pdf.SetFont("helvetica", "", 14)
	pdf.SetX(margin)
	pdf.SetY(y)
	pdf.Cell(nil, "TAX INVOICE")

	// Invoice meta (right-aligned)
	pdf.SetFont("helvetica", "", 10)
	pdf.SetX(pageW - margin - 200)
	pdf.SetY(y)
	pdf.Cell(nil, fmt.Sprintf("Invoice #: %s", inv.InvoiceNumber))
	y += 16
	if inv.IssuedAt != nil {
		pdf.SetX(pageW - margin - 200)
		pdf.SetY(y)
		pdf.Cell(nil, fmt.Sprintf("Date: %s", inv.IssuedAt.Format("02 Jan 2006")))
		y += 14
	}
	if inv.DueDate != nil {
		pdf.SetX(pageW - margin - 200)
		pdf.SetY(y)
		pdf.Cell(nil, fmt.Sprintf("Due Date: %s", inv.DueDate.Format("02 Jan 2006")))
		y += 14
	}

	// --- Bill To ---
	y += 10
	pdf.SetFont("helvetica", "", 10)
	pdf.SetX(margin)
	pdf.SetY(y)
	pdf.Cell(nil, "Bill To:")
	y += 14

	pdf.SetFont("helvetica", "", 10)
	pdf.SetX(margin)
	pdf.SetY(y)
	pdf.Cell(nil, customer.Name)
	y += 14

	if customer.Address != "" {
		pdf.SetX(margin)
		pdf.SetY(y)
		pdf.Cell(nil, customer.Address)
		y += 14
	}
	if customer.Phone != "" {
		pdf.SetX(margin)
		pdf.SetY(y)
		pdf.Cell(nil, fmt.Sprintf("Phone: %s", customer.Phone))
		y += 14
	}
	if customer.GSTIN != "" {
		pdf.SetX(margin)
		pdf.SetY(y)
		pdf.Cell(nil, fmt.Sprintf("GSTIN: %s", customer.GSTIN))
		y += 14
	}

	// --- Line Items Table ---
	y += 15

	// Table header
	cols := []struct {
		label string
		width float64
	}{
		{"#", 25},
		{"Description", contentW - 25 - 50 - 40 - 60 - 55 - 55 - 55},
		{"HSN", 50},
		{"Qty", 40},
		{"Rate", 60},
		{"GST", 55},
		{"Amount", 55},
	}

	// Draw header background
	pdf.SetLineWidth(0.5)
	pdf.SetFillColor(240, 240, 240)
	pdf.RectFromUpperLeftWithStyle(margin, y, contentW, 18, "F")

	pdf.SetFont("helvetica", "", 9)
	x := margin
	for _, col := range cols {
		pdf.SetX(x + 3)
		pdf.SetY(y + 4)
		pdf.Cell(nil, col.label)
		x += col.width
	}
	y += 20

	// Table rows
	pdf.SetFont("helvetica", "", 9)
	for i, item := range inv.LineItems {
		x = margin

		// Row #
		pdf.SetX(x + 3)
		pdf.SetY(y)
		pdf.Cell(nil, fmt.Sprintf("%d", i+1))
		x += cols[0].width

		// Description
		pdf.SetX(x + 3)
		pdf.SetY(y)
		desc := item.Description
		if len(desc) > 30 {
			desc = desc[:30] + "..."
		}
		pdf.Cell(nil, desc)
		x += cols[1].width

		// HSN
		pdf.SetX(x + 3)
		pdf.SetY(y)
		hsn := ""
		if item.HSNCode != nil {
			hsn = *item.HSNCode
		}
		pdf.Cell(nil, hsn)
		x += cols[2].width

		// Qty
		pdf.SetX(x + 3)
		pdf.SetY(y)
		pdf.Cell(nil, formatNum(item.Quantity))
		x += cols[3].width

		// Rate
		pdf.SetX(x + 3)
		pdf.SetY(y)
		pdf.Cell(nil, formatCurrency(item.UnitPrice))
		x += cols[4].width

		// GST
		pdf.SetX(x + 3)
		pdf.SetY(y)
		pdf.Cell(nil, fmt.Sprintf("%.0f%%", item.GSTRate))
		x += cols[5].width

		// Amount
		pdf.SetX(x + 3)
		pdf.SetY(y)
		pdf.Cell(nil, formatCurrency(item.Total))

		y += 16

		// Draw row separator
		pdf.SetLineWidth(0.3)
		pdf.Line(margin, y-2, margin+contentW, y-2)
	}

	// --- Totals ---
	y += 10
	totalsX := pageW - margin - 160

	drawTotal := func(label string, amount float64) {
		pdf.SetFont("helvetica", "", 10)
		pdf.SetX(totalsX)
		pdf.SetY(y)
		pdf.Cell(nil, label)
		pdf.SetX(totalsX + 100)
		pdf.Cell(nil, formatCurrency(amount))
		y += 16
	}

	drawTotal("Subtotal:", inv.Subtotal)

	if inv.GSTType == GSTIntraState {
		if inv.CGSTTotal > 0 {
			drawTotal("CGST:", inv.CGSTTotal)
			drawTotal("SGST:", inv.SGSTTotal)
		}
	} else if inv.GSTType == GSTInterState {
		if inv.IGSTTotal > 0 {
			drawTotal("IGST:", inv.IGSTTotal)
		}
	}

	// Total line (bold)
	pdf.SetLineWidth(0.5)
	pdf.Line(totalsX, y-4, totalsX+160, y-4)
	pdf.SetFont("helvetica", "", 12)
	pdf.SetX(totalsX)
	pdf.SetY(y)
	pdf.Cell(nil, "Total:")
	pdf.SetX(totalsX + 100)
	pdf.Cell(nil, FormatINR(inv.Total))
	y += 20

	// --- Amount in words ---
	pdf.SetFont("helvetica", "", 9)
	pdf.SetX(margin)
	pdf.SetY(y)
	pdf.Cell(nil, inv.AmountInWords)
	y += 20

	// --- QR Code + Payment Link ---
	if inv.PaymentLinkURL != nil && *inv.PaymentLinkURL != "" {
		qrPNG, err := goqrcode.Encode(*inv.PaymentLinkURL, goqrcode.Medium, 150)
		if err == nil {
			imgHolder, err := gopdf.ImageHolderByBytes(qrPNG)
			if err == nil {
				pdf.ImageByHolder(imgHolder, margin, y, &gopdf.Rect{W: 80, H: 80})
			}
		}

		pdf.SetFont("helvetica", "", 9)
		pdf.SetX(margin + 90)
		pdf.SetY(y + 10)
		pdf.Cell(nil, "Scan to pay or visit:")
		pdf.SetX(margin + 90)
		pdf.SetY(y + 24)
		pdf.Cell(nil, *inv.PaymentLinkURL)
		y += 90
	}

	// --- Bank Details ---
	if owner.BankName != "" {
		pdf.SetFont("helvetica", "", 9)
		pdf.SetX(margin)
		pdf.SetY(y)
		pdf.Cell(nil, "Bank Details:")
		y += 14
		pdf.SetX(margin)
		pdf.SetY(y)
		pdf.Cell(nil, fmt.Sprintf("Bank: %s  |  A/C: %s  |  IFSC: %s", owner.BankName, owner.AccountNo, owner.IFSC))
		y += 14
	}

	// --- Footer ---
	pdf.SetFont("helvetica", "", 8)
	pdf.SetX(margin)
	pdf.SetY(800)
	pdf.Cell(nil, "This is a computer-generated invoice and does not require a signature.")

	var buf bytes.Buffer
	if _, err := pdf.WriteTo(&buf); err != nil {
		return nil, fmt.Errorf("writing PDF: %w", err)
	}

	return buf.Bytes(), nil
}

func formatNum(f float64) string {
	if f == math.Floor(f) {
		return fmt.Sprintf("%.0f", f)
	}
	return fmt.Sprintf("%.2f", f)
}

func formatCurrency(f float64) string {
	return fmt.Sprintf("%.2f", f)
}
