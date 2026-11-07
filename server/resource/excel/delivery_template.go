package excel

import _ "embed"

// DeliveryTemplate is the supplied eight-column delivery note workbook.
//
//go:embed delivery_template.xlsx
var DeliveryTemplate []byte
