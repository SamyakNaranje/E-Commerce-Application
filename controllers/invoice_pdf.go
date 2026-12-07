package controllers

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

var invoicePDFEscape = strings.NewReplacer("\\", "\\\\", "(", "\\(", ")", "\\)")
var invoicePDFPunctuation = strings.NewReplacer("–", "-", "—", "-", "’", "'", "·", "-")

func invoicePDFText(value string) string {
	return strings.Map(func(r rune) rune {
		if r >= 32 && r <= 126 {
			return r
		}
		if r == '\n' || r == '\t' || r == '\r' {
			return ' '
		}
		return '?'
	}, invoicePDFPunctuation.Replace(value))
}

func invoiceWrap(value string, width int) []string {
	var lines []string
	line := ""
	for _, word := range strings.Fields(value) {
		if line != "" && len(line)+1+len(word) > width {
			lines = append(lines, line)
			line = ""
		}
		for len(word) > width {
			lines = append(lines, word[:width])
			word = word[width:]
		}
		if line != "" {
			line += " "
		}
		line += word
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}

type invoicePage struct{ strings.Builder }

func (p *invoicePage) text(x, y, size int, font, color, value string) {
	fmt.Fprintf(p, "%s rg BT /%s %d Tf %d %d Td (%s) Tj ET\n", color, font, size, x, y, invoicePDFEscape.Replace(invoicePDFText(value)))
}
func (p *invoicePage) block(x, y, w, h int, color string) {
	fmt.Fprintf(p, "%s rg %d %d %d %d re f\n", color, x, y, w, h)
}
func (p *invoicePage) number(x, y int, value string) {
	p.text(x-6*len(value), y, 10, "F3", invoiceInk, value)
}

const (
	invoiceRose = "0.46 0.16 0.25"
	invoiceInk  = "0.19 0.13 0.15"
)

const (
	defaultInvoiceHeader = "#762941"
	defaultInvoiceTable  = "#f6c7d6"
)

type invoicePalette struct{ header, table, headerText, tableText string }

func newInvoicePalette(header, table string) (invoicePalette, error) {
	if header == "" {
		header = defaultInvoiceHeader
	}
	if table == "" {
		table = defaultInvoiceTable
	}
	headerRGB, headerText, err := invoiceRGB(header)
	if err != nil {
		return invoicePalette{}, err
	}
	tableRGB, tableText, err := invoiceRGB(table)
	if err != nil {
		return invoicePalette{}, err
	}
	if strings.EqualFold(table, defaultInvoiceTable) {
		tableText = invoiceRose
	}
	return invoicePalette{headerRGB, tableRGB, headerText, tableText}, nil
}

func invoiceRGB(value string) (string, string, error) {
	if len(value) != 7 || value[0] != '#' {
		return "", "", errors.New("Choose a valid six-digit invoice color.")
	}
	number, err := strconv.ParseUint(value[1:], 16, 24)
	if err != nil {
		return "", "", errors.New("Choose a valid six-digit invoice color.")
	}
	r, g, b := float64(number>>16)/255, float64((number>>8)&255)/255, float64(number&255)/255
	linear := func(v float64) float64 {
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	foreground := "0 0 0"
	if .2126*linear(r)+.7152*linear(g)+.0722*linear(b) < .179 {
		foreground = "1 1 1"
	}
	return fmt.Sprintf("%.2f %.2f %.2f", r, g, b), foreground, nil
}

func invoicePDF(doc invoiceDocument, palette invoicePalette) []byte {
	var pages []string
	var page *invoicePage
	y := 0
	startPage := func(first bool) {
		page = &invoicePage{}
		page.block(0, 748, 595, 94, palette.header)
		page.text(42, 791, 28, "F2", palette.headerText, doc.Seller)
		page.text(42, 767, 12, "F1", palette.headerText, "Paid invoice  /  "+doc.Number)
		y = 723
		if first {
			page.text(42, y, 10, "F2", invoiceInk, "Order date (IST)")
			page.text(330, y, 10, "F2", invoiceInk, "Payment recorded (IST)")
			y -= 16
			page.text(42, y, 10, "F1", invoiceInk, doc.OrderDate)
			page.text(330, y, 10, "F1", invoiceInk, doc.PaidDate)
			y -= 22
			page.text(42, y, 10, "F1", invoiceInk, "Payment: "+doc.Payment)
			if doc.Reference != "" {
				for _, line := range invoiceWrap(invoicePDFText("Transaction reference: "+doc.Reference), 62) {
					y -= 14
					page.text(42, y, 10, "F1", invoiceInk, line)
				}
			}
			if doc.Coupon != "" {
				for _, line := range invoiceWrap(invoicePDFText("Coupon: "+doc.Coupon), 62) {
					y -= 14
					page.text(42, y, 10, "F1", invoiceInk, line)
				}
			}
			y -= 22
			page.text(42, y, 10, "F2", invoiceInk, doc.AddressLabel)
			for _, line := range invoiceWrap(invoicePDFText(doc.Address), 62) {
				y -= 14
				page.text(42, y, 10, "F1", invoiceInk, line)
			}
			y -= 19
		}
		page.block(42, y-23, 511, 23, palette.table)
		page.text(51, y-15, 10, "F2", palette.tableText, "Item")
		page.text(309, y-15, 10, "F2", palette.tableText, "Qty")
		page.text(378, y-15, 10, "F2", palette.tableText, "Unit (INR)")
		page.text(480, y-15, 10, "F2", palette.tableText, "Total (INR)")
		y -= 23
	}
	finishPage := func() {
		page.block(42, 40, 511, 1, palette.table)
		page.text(42, 25, 9, "F1", invoiceRose, "Thank you for shopping with "+doc.Seller+".")
		page.text(503, 25, 9, "F1", invoiceRose, fmt.Sprintf("Page %d", len(pages)+1))
		pages = append(pages, page.String())
	}
	startPage(true)
	for i, item := range doc.Items {
		lines := invoiceWrap(invoicePDFText(item.Name), 29)
		height := 12*max(1, len(lines)) + 12
		if y-height < 164 {
			finishPage()
			startPage(false)
		}
		if i%2 == 0 {
			page.block(42, y-height, 511, height, "0.99 0.96 0.97")
		}
		for pos, line := range lines {
			page.text(51, y-15-pos*12, 10, "F1", invoiceInk, line)
		}
		page.number(332, y-15, fmt.Sprint(item.Quantity))
		page.number(451, y-15, item.UnitPrice)
		page.number(543, y-15, item.Total)
		y -= height
	}
	y -= 20
	for i, total := range doc.Totals {
		labelColor, amountColor := invoiceRose, invoiceInk
		if i == len(doc.Totals)-1 {
			page.block(276, y-7, 277, 24, palette.table)
			labelColor, amountColor = palette.tableText, palette.tableText
		}
		amount := "INR " + total.Value
		page.text(287, y+1, 10, "F2", labelColor, total.Label)
		page.text(543-6*len(amount), y+1, 10, "F3", amountColor, amount)
		y -= 22
	}
	finishPage()
	return writeInvoicePDF(pages)
}

func writeInvoicePDF(pages []string) []byte {
	out := bytes.NewBufferString("%PDF-1.4\n")
	objects := make([]int, 5+len(pages)*2)
	write := func(id int, body string) {
		objects[id-1] = out.Len()
		fmt.Fprintf(out, "%d 0 obj\n%s\nendobj\n", id, body)
	}
	write(1, "<< /Type /Catalog /Pages 2 0 R >>")
	var kids strings.Builder
	for i := range pages {
		fmt.Fprintf(&kids, "%d 0 R ", 6+i*2)
	}
	write(2, fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] >>", len(pages), kids.String()))
	write(3, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	write(4, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold >>")
	write(5, "<< /Type /Font /Subtype /Type1 /BaseFont /Courier >>")
	for i, content := range pages {
		id := 6 + i*2
		write(id, fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 3 0 R /F2 4 0 R /F3 5 0 R >> >> /Contents %d 0 R >>", id+1))
		write(id+1, fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(content), content))
	}
	xref := out.Len()
	fmt.Fprintf(out, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range objects {
		fmt.Fprintf(out, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return out.Bytes()
}
