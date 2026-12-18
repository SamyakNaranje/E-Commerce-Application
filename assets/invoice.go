package assets

import _ "embed"

// InvoiceCSS keeps offline HTML invoices styled like the account and checkout previews.
//
//go:embed invoice-view.css
var InvoiceCSS string
