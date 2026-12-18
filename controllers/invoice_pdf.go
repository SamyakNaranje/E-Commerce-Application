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
func (p *invoicePage) roundedBlock(x, y, w, h, radius int, color string) {
	right, top := x+w, y+h
	k := int(float64(radius) * 0.55)
	fmt.Fprintf(p, "%s rg %d %d m %d %d l ", color, x+radius, y, right-radius, y)
	fmt.Fprintf(p, "%d %d %d %d %d %d c %d %d l ", right-radius+k, y, right, y+radius-k, right, y+radius, right, top-radius)
	fmt.Fprintf(p, "%d %d %d %d %d %d c %d %d l ", right, top-radius+k, right-radius+k, top, right-radius, top, x+radius, top)
	fmt.Fprintf(p, "%d %d %d %d %d %d c %d %d l ", x+radius-k, top, x, top-radius+k, x, top-radius, x, y+radius)
	fmt.Fprintf(p, "%d %d %d %d %d %d c h f\n", x, y+radius-k, x+radius-k, y, x+radius, y)
}

const (
	invoiceRose = "0.46 0.16 0.25"
	invoiceInk  = "0.19 0.13 0.15"
)

const (
	defaultInvoiceHeader = "#c86a88"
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
	return fmt.Sprintf("%.4f %.4f %.4f", r, g, b), foreground, nil
}

func invoiceMoneyText(amount string) string {
	whole, fraction, _ := strings.Cut(strings.TrimPrefix(amount, "-"), ".")
	if len(whole) > 3 {
		grouped := whole[len(whole)-3:]
		whole = whole[:len(whole)-3]
		for len(whole) > 2 {
			grouped = whole[len(whole)-2:] + "," + grouped
			whole = whole[:len(whole)-2]
		}
		whole += "," + grouped
	}
	return whole + "." + fraction
}

func invoiceMoneyLayout(amount string, size int) (string, int) {
	amount = invoiceMoneyText(amount)
	width := int(float64(size) * (float64(len(amount))*0.556 - float64(strings.Count(amount, ",")+1)*0.278))
	return amount, width + size
}

func (p *invoicePage) money(right, y, size int, font, color, amount string) {
	if amount == "" {
		p.text(right-6, y, size, font, color, "-")
		return
	}
	negative := strings.HasPrefix(amount, "-")
	amount, width := invoiceMoneyLayout(amount, size)
	x := right - width
	scale := float64(size) / 11
	if negative {
		p.text(x-size/2, y, size, font, color, "-")
	}
	fmt.Fprintf(p, "q %.3f 0 0 %.3f %d %d cm %s RG 1 w 1 8 m 8 8 l S 1 6 m 8 6 l S 2 8 m 7 8 7 4 2 4 c 7 0 l S Q\n", scale, scale, x, y, color)
	p.text(x+size, y, size, font, color, amount)
}

func (p *invoicePage) savingsBanner(top int, amount string) {
	const green = "0.031 0.38 0.169"
	p.roundedBlock(38, top-76, 519, 76, 8, "0.341 0.675 0.439")
	p.roundedBlock(39, top-75, 517, 74, 7, "0.906 0.98 0.922")
	const size = 28
	_, width := invoiceMoneyLayout(amount, size)
	left := (595 - width - 32) / 2
	// Draw the price tag as a vector so it prints without an icon font.
	fmt.Fprintf(p, "q 1 0 0 1 %d %d cm %s RG 1.6 w 1 j 2 10 m 14 22 l 22 22 l 22 14 l 10 2 l h S 18 18 m 18 19.4 16 19.4 16 18 c 16 16.6 18 16.6 18 18 c S Q\n", left, top-40, green)
	p.money(left+32+width, top-39, size, "F2", green, amount)
	p.text(220, top-60, 12, "F1", green, "You saved on your shopping!")
}

func invoicePDF(doc invoiceDocument, palette invoicePalette) []byte {
	const muted = "0.45 0.36 0.40"
	const soft = "0.98 0.95 0.96"
	const white = "1 1 1"
	const line = "0.93 0.84 0.87"
	var pages []*invoicePage
	var page *invoicePage
	y := 0
	startPage := func(first bool) {
		page = &invoicePage{}
		pages = append(pages, page)
		page.block(0, 728, 595, 114, palette.header)
		page.block(0, 724, 595, 4, palette.table)
		// Keep the brand and invoice identifiers separate on every page.
		page.roundedBlock(38, 755, 60, 60, 30, palette.table)
		page.text(49, 777, 26, "F3", palette.tableText, "BH")
		page.text(113, 786, 34, "F3", palette.headerText, doc.Seller)
		page.text(115, 764, 12, "F1", palette.headerText, "by VM Enterprises")
		page.block(401, 751, 1, 68, palette.table)
		page.text(447, 811, 9, "F2", palette.headerText, "SHOPPING INVOICE")
		numberSize := max(10, min(18, 210/max(1, len(doc.Number))))
		page.text(489-(len(doc.Number)*556+444)*numberSize/2000, 785, numberSize, "F2", palette.headerText, doc.Number)
		badgeWidth := max(78, 20+8*len(doc.PaymentStatus))
		page.roundedBlock(489-badgeWidth/2, 750, badgeWidth, 22, 11, palette.table)
		page.text(489-len(doc.PaymentStatus)*3, 757, 10, "F2", palette.tableText, doc.PaymentStatus)
		y = 700
		if !first {
			return
		}
		fact := func(x, top int, label, value string) {
			page.text(x, top, 9, "F2", invoiceRose, label)
			page.text(x, top-17, 11, "F1", invoiceInk, value)
		}
		fact(38, y, "ORDER DATE (IST)", doc.OrderDate)
		fact(310, y, "PAYMENT RECORDED (IST)", doc.PaidDate)
		fact(38, y-42, "PAYMENT METHOD", doc.Payment)
		coupon := doc.Coupon
		if coupon == "" {
			coupon = "-"
		}
		fact(310, y-42, "COUPON APPLIED", coupon)
		y -= 78
		addressLines := invoiceWrap(invoicePDFText(doc.Address), 86)
		customerLines := invoiceWrap(invoicePDFText(strings.TrimSpace(doc.Customer+"  |  "+doc.Phone)), 75)
		boxHeight := 42 + 13*(len(addressLines)+len(customerLines))
		page.roundedBlock(38, y-boxHeight, 519, boxHeight, 8, soft)
		page.text(51, y-17, 9, "F2", invoiceRose, strings.ToUpper(doc.AddressLabel))
		cursor := y - 34
		for _, text := range customerLines {
			page.text(51, cursor, 11, "F2", invoiceInk, text)
			cursor -= 13
		}
		for _, text := range addressLines {
			page.text(51, cursor, 10, "F1", invoiceInk, text)
			cursor -= 13
		}
		y -= boxHeight + 12
		if doc.Reference != "" {
			for _, part := range invoiceWrap(invoicePDFText("Transaction reference: "+doc.Reference), 78) {
				page.text(38, y-8, 9, "F1", muted, part)
				y -= 12
			}
		}
	}
	shoppingHeader := func() {
		columnText := palette.headerText
		if rose, _, _ := invoiceRGB(defaultInvoiceHeader); palette.header == rose {
			columnText = white
		}
		page.text(38, y-21, 21, "F2", invoiceRose, "Your shopping")
		y -= 34
		page.block(38, y-29, 519, 29, palette.header)
		for _, x := range []int{225, 283, 370, 469} {
			page.block(x, y-29, 1, 29, soft)
		}
		for i, title := range []string{"Item", "Qty", "MRP", "Unit price", "Total"} {
			page.text([]int{49, 243, 313, 390, 497}[i], y-19, 13, "F2", columnText, title)
		}
		y -= 29
	}
	startPage(true)
	shoppingHeader()
	for _, item := range doc.Items {
		lines := invoiceWrap(invoicePDFText(item.Name), 23)
		height := 28 + 14*(len(lines)-1)
		if y-height < 68 {
			startPage(false)
			shoppingHeader()
		}
		for _, x := range []int{38, 225, 283, 370, 469, 556} {
			page.block(x, y-height, 1, height, line)
		}
		page.block(38, y-height, 519, 1, line)
		for pos, label := range lines {
			page.text(50, y-18-pos*14, 12, "F1", invoiceInk, label)
		}
		qty := fmt.Sprint(item.Quantity)
		page.text(254-len(qty)*3, y-18, 12, "F1", invoiceInk, qty)
		for i, value := range []string{item.MRP, item.UnitPrice, item.Total} {
			size := 12
			if value == "" {
				page.text([]int{325, 417, 510}[i], y-18, 12, "F1", muted, "-")
				continue
			}
			_, width := invoiceMoneyLayout(value, size)
			for width > 80 && size > 7 {
				size--
				_, width = invoiceMoneyLayout(value, size)
			}
			page.money([]int{327, 420, 513}[i]+width/2, y-18, size, "F1", invoiceInk, value)
		}
		y -= height
	}
	if y < 302 {
		startPage(false)
	}
	y -= 14
	if doc.MRPTotal == "" {
		page.text(38, y, 9, "F1", muted, "Savings include coupon discounts and price reductions on items with a recorded MRP.")
		y -= 16
	}
	page.roundedBlock(38, y-100, 251, 100, 5, "0.988 0.925 0.937")
	for i, field := range []invoiceField{{"MRP total", doc.MRPTotal}, {"Beauty Hub subtotal", doc.StoreSubtotal}, {doc.SavingsLabel, doc.Savings}} {
		baseline := y - 21 - i*32
		page.text(50, baseline, 11, "F1", invoiceInk, field.Label)
		if field.Value == "" {
			page.text(210, baseline, 11, "F1", muted, "Not available")
		} else {
			page.money(275, baseline, 11, "F1", invoiceInk, field.Value)
		}
		if i < 2 {
			page.block(48, baseline-11, 230, 1, line)
		}
	}
	for i, total := range doc.Totals {
		if i == len(doc.Totals)-1 {
			page.roundedBlock(308, y-100, 249, 28, 5, palette.header)
			page.text(319, y-90, 13, "F2", palette.headerText, total.Label)
			page.money(545, y-90, 13, "F2", palette.headerText, total.Value)
		} else {
			label, value := total.Label, total.Value
			if label == "Discount" {
				label = "Coupon discount"
				if value != "0.00" {
					value = "-" + value
				}
			}
			if label == "Delivery charge" {
				label = "Delivery"
			}
			page.text(318, y-14-i*23, 12, "F1", invoiceInk, label)
			page.money(545, y-14-i*23, 12, "F1", invoiceInk, value)
			if i < 2 {
				page.block(310, y-22-i*23, 245, 1, line)
			}
		}
	}
	y -= 116
	if doc.Savings != "0.00" {
		page.savingsBanner(y, doc.Savings)
		y -= 76
	}
	page.text(41, y-21, 11, "F2", invoiceRose, "Thank you for shopping with "+doc.Seller+".")
	contents := make([]string, 0, len(pages))
	for i, p := range pages {
		p.block(38, 51, 519, 1, palette.table)
		p.text(444, 36, 9, "F1", muted, fmt.Sprintf("%s / Page %d of %d", doc.Number, i+1, len(pages)))
		contents = append(contents, p.String())
	}
	return writeInvoicePDF(contents)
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
	write(5, "<< /Type /Font /Subtype /Type1 /BaseFont /Times-Bold >>")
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
