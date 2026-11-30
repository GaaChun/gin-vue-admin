package service

import (
	"testing"

	"github.com/shopspring/decimal"
)

func TestParseDecimalBoundaries(t *testing.T) {
	if _, err := ParseDecimal("99999999999999.9999", QuantityRule, "quantity"); err != nil { t.Fatalf("maximum quantity rejected: %v", err) }
	for _, input := range []string{"1.00000", "100000000000000", "-100000000000000", "1e3", "--1", "+1", "NaN"} {
		if _, err := ParseDecimal(input, QuantityRule, "quantity"); err == nil { t.Fatalf("invalid quantity %q accepted", input) }
	}
	if got, err := ParseDecimal("0", PriceRule, "unitPrice"); err != nil || !got.IsZero() { t.Fatalf("zero price must be accepted: %v", err) }
	if got, err := ParseDecimal("0", QuantityRule, "quantity"); err != nil || !got.IsZero() { t.Fatalf("zero quantity must be accepted: %v", err) }
	for _, input := range []string{"-99999999999999.9999", "-0.0001"} {
		if _, err := ParseDecimal(input, QuantityRule, "quantity"); err != nil { t.Fatalf("negative quantity %q rejected: %v", input, err) }
	}
	for _, rule := range []DecimalRule{FactorRule, {Scale: 4, MaxInteger: 14, AllowZero: true}} {
		if _, err := ParseDecimal("-1", rule, "value"); err == nil { t.Fatal("negative value accepted by nonnegative rule") }
	}
}

func TestLineAmountsRoundEachLineBeforeSumming(t *testing.T) {
	quantity := decimal.RequireFromString("0.3333")
	price := decimal.RequireFromString("0.05")
	factor := decimal.RequireFromString("1")
	first, err := CalculateLine(quantity, price, factor)
	if err != nil { t.Fatal(err) }
	second, err := CalculateLine(quantity, price, factor)
	if err != nil { t.Fatal(err) }
	if got := FormatDecimal(SumAmounts([]LineAmounts{first, second}), 2); got != "0.04" { t.Fatalf("two rounded lines totalled %s, want 0.04", got) }
	if got := FormatDecimal(first.BaseQuantity, 10); got != "0.3333000000" { t.Fatalf("base quantity %s", got) }
}

func TestEnteredAmountIsAuthoritativeAndDerivedPriceIsBounded(t *testing.T) {
	for _, tc := range []struct { quantity, amount, price string }{
		{"3", "10.00", "3.3333"},
		{"10000", "9.99", "0.0010"},
		{"2", "0.01", "0.0050"},
		{"2", "0", "0.0000"},
		{"-3", "10.00", "-3.3333"},
		{"3", "-10.00", "-3.3333"},
		{"-3", "-10.00", "3.3333"},
	} {
		quantity := decimal.RequireFromString(tc.quantity)
		price, amount, err := ResolveLinePrice(quantity, "ignored", &tc.amount)
		if err != nil || price.StringFixed(4) != tc.price || amount == nil || amount.StringFixed(2) != decimal.RequireFromString(tc.amount).StringFixed(2) {
			t.Fatalf("%#v price=%s amount=%v err=%v", tc, price, amount, err)
		}
	}
	for _, input := range []string{"1.001", "1e3", "NaN", "1000000000000000000000000000000000000"} {
		if _, _, err := ResolveLinePrice(decimal.NewFromInt(1), "1", &input); err == nil {
			t.Fatalf("invalid amount %q accepted", input)
		}
	}
	overflow := "10000000000"
	if _, _, err := ResolveLinePrice(decimal.RequireFromString("0.0001"), "1", &overflow); err == nil {
		t.Fatal("out-of-range derived price accepted")
	}
	price, amount, err := ResolveLinePrice(decimal.NewFromInt(3), "2.5", nil)
	if err != nil || price.StringFixed(4) != "2.5000" || amount != nil {
		t.Fatalf("ordinary price changed: %s %v %v", price, amount, err)
	}
}

func TestZeroQuantityRetainsEnteredPriceAndAmountWithoutDivision(t *testing.T) {
	for _, amountInput := range []string{"0", "12.34"} {
		price, amount, err := ResolveLinePrice(decimal.Zero, "9.5", &amountInput)
		if err != nil || price.String() != "9.5" || amount == nil || amount.String() != decimal.RequireFromString(amountInput).String() {
			t.Fatalf("zero quantity price=%s amount=%v err=%v", price, amount, err)
		}
		line, err := CalculateLine(decimal.Zero, price, decimal.NewFromInt(1))
		if err != nil || !line.BaseQuantity.IsZero() || !line.Amount.IsZero() { t.Fatalf("zero quantity line=%#v err=%v", line, err) }
	}
	line, err := CalculateLine(decimal.NewFromInt(-2), decimal.RequireFromString("1.25"), decimal.NewFromInt(3))
	if err != nil || line.BaseQuantity.String() != "-6" || line.Amount.StringFixed(2) != "-2.50" { t.Fatalf("negative quantity line=%#v err=%v", line, err) }
	line, err = CalculateLine(decimal.NewFromInt(-2), decimal.RequireFromString("-1.25"), decimal.NewFromInt(3))
	if err != nil || line.Amount.StringFixed(2) != "2.50" { t.Fatalf("negative quantity and price line=%#v err=%v", line, err) }
	if _, err := CalculateLine(decimal.Zero, decimal.Zero, decimal.Zero); err == nil { t.Fatal("zero conversion factor accepted") }
}
