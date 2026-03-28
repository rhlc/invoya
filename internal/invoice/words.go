package invoice

import (
	"fmt"
	"math"
	"strings"
)

var ones = []string{
	"", "One", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine",
	"Ten", "Eleven", "Twelve", "Thirteen", "Fourteen", "Fifteen", "Sixteen",
	"Seventeen", "Eighteen", "Nineteen",
}

var tens = []string{
	"", "", "Twenty", "Thirty", "Forty", "Fifty", "Sixty", "Seventy", "Eighty", "Ninety",
}

// AmountInWords converts a numeric amount to Indian English words.
// e.g., 12345.50 → "Rupees Twelve Thousand Three Hundred and Forty-Five and Fifty Paise Only"
func AmountInWords(amount float64) string {
	if amount == 0 {
		return "Rupees Zero Only"
	}

	rupees := int64(math.Floor(amount))
	paise := int64(math.Round((amount - float64(rupees)) * 100))

	var parts []string
	parts = append(parts, "Rupees")

	if rupees > 0 {
		parts = append(parts, indianNumberToWords(rupees))
	}

	if paise > 0 {
		parts = append(parts, "and", indianNumberToWords(paise), "Paise")
	}

	parts = append(parts, "Only")
	return strings.Join(parts, " ")
}

// indianNumberToWords converts a number using Indian numbering system
// (lakhs and crores instead of millions and billions).
func indianNumberToWords(n int64) string {
	if n == 0 {
		return ""
	}
	if n < 0 {
		return "Minus " + indianNumberToWords(-n)
	}

	var parts []string

	// Crores (10,000,000)
	if n >= 10000000 {
		parts = append(parts, indianNumberToWords(n/10000000), "Crore")
		n %= 10000000
	}

	// Lakhs (100,000)
	if n >= 100000 {
		parts = append(parts, indianNumberToWords(n/100000), "Lakh")
		n %= 100000
	}

	// Thousands
	if n >= 1000 {
		parts = append(parts, indianNumberToWords(n/1000), "Thousand")
		n %= 1000
	}

	// Hundreds
	if n >= 100 {
		parts = append(parts, ones[n/100], "Hundred")
		n %= 100
		if n > 0 {
			parts = append(parts, "and")
		}
	}

	// Tens and ones
	if n >= 20 {
		word := tens[n/10]
		if n%10 > 0 {
			word += "-" + ones[n%10]
		}
		parts = append(parts, word)
	} else if n > 0 {
		parts = append(parts, ones[n])
	}

	return strings.Join(parts, " ")
}

// FormatINR formats an amount as Indian Rupees with commas.
// e.g., 1234567.89 → "₹12,34,567.89"
func FormatINR(amount float64) string {
	rupees := int64(math.Floor(amount))
	paise := int64(math.Round((amount - float64(rupees)) * 100))

	// Format with Indian comma grouping
	s := formatIndianCommas(rupees)

	if paise > 0 {
		return fmt.Sprintf("₹%s.%02d", s, paise)
	}
	return fmt.Sprintf("₹%s.00", s)
}

func formatIndianCommas(n int64) string {
	if n < 0 {
		return "-" + formatIndianCommas(-n)
	}
	if n < 1000 {
		return fmt.Sprintf("%d", n)
	}

	// Last three digits
	last3 := n % 1000
	rest := n / 1000

	// Remaining digits in groups of 2 (Indian system)
	var groups []string
	for rest > 0 {
		groups = append([]string{fmt.Sprintf("%02d", rest%100)}, groups...)
		rest /= 100
	}

	// Remove leading zero from first group
	if len(groups) > 0 {
		groups[0] = strings.TrimLeft(groups[0], "0")
		if groups[0] == "" {
			groups = groups[1:]
		}
	}

	prefix := strings.Join(groups, ",")
	if prefix == "" {
		return fmt.Sprintf("%d", last3)
	}
	return fmt.Sprintf("%s,%03d", prefix, last3)
}
