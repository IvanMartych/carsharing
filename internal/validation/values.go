package validation

import (
	"math"
	"net/mail"
	"strconv"
	"strings"
	"unicode/utf8"
)

func Text(value string, maximum int) bool {
	length := utf8.RuneCountInString(value)
	return utf8.ValidString(value) && length > 0 && length <= maximum
}

func Email(value string) (string, bool) {
	value = strings.ToLower(strings.TrimSpace(value))
	if len(value) > 254 {
		return value, false
	}
	for _, character := range value {
		if character > 127 {
			return value, false
		}
	}
	parsed, err := mail.ParseAddress(value)
	_, domain, hasAt := strings.Cut(value, "@")
	return value, err == nil && parsed.Address == value && hasAt && strings.Count(value, "@") == 1 && strings.Contains(domain, ".")
}

func Digits(value string, count int) bool {
	if len(value) != count {
		return false
	}
	for _, digit := range value {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	return true
}

func Phone(value *string) (*string, bool) {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil, true
	}
	phone := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(strings.TrimSpace(*value))
	if !strings.HasPrefix(phone, "+") || len(phone) < 11 || len(phone) > 16 || !Digits(phone[1:], len(phone)-1) {
		return nil, false
	}
	return &phone, true
}

// Milli проверяет десятичную строку без перевода в двоичный float.
func Milli(value string, minimum, maximum int64) bool {
	parts := strings.Split(value, ".")
	if len(parts) > 2 || parts[0] == "" || len(parts[0]) > 9 || !Digits(parts[0], len(parts[0])) {
		return false
	}
	fraction := "000"
	if len(parts) == 2 {
		if len(parts[1]) < 1 || len(parts[1]) > 3 || !Digits(parts[1], len(parts[1])) {
			return false
		}
		fraction = parts[1] + strings.Repeat("0", 3-len(parts[1]))
	}
	whole, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return false
	}
	decimal, err := strconv.ParseInt(fraction, 10, 64)
	return err == nil && whole*1000+decimal >= minimum && whole*1000+decimal <= maximum
}

func Coordinate(value *float64, maximum float64) bool {
	return value != nil && !math.IsNaN(*value) && !math.IsInf(*value, 0) && *value >= -maximum && *value <= maximum
}

func CoordinateText(value float64) string {
	rounded := math.Round(value*1000000) / 1000000
	if rounded == 0 {
		return "0.000000"
	}
	return strconv.FormatFloat(rounded, 'f', 6, 64)
}

func VIN(value string) (string, bool) {
	value = strings.ToUpper(strings.TrimSpace(value))
	if len(value) != 17 {
		return value, false
	}
	for _, character := range value {
		if !strings.ContainsRune("ABCDEFGHJKLMNPRSTUVWXYZ0123456789", character) {
			return value, false
		}
	}
	return value, true
}
