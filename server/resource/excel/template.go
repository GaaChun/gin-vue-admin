package excel

import _ "embed"

// CustomerStatementTemplate is the supplied customer statement workbook.
//
//go:embed customer_statement_template.xlsx
var CustomerStatementTemplate []byte

// CustomerStatementDeliveryTemplate is the supplied delivery-based statement sample.
//
//go:embed customer_statement_delivery_template.xlsx
var CustomerStatementDeliveryTemplate []byte
