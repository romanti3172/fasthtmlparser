package fasthtmlparser

// parseDecimal reads a number as .NET reads it into a decimal and writes it as decimal.ToString() does: a sign, digits
// and a '.', the scale kept ("1.50"), no exponent. The text is [+-]digits[.digits], at least one digit; with exponent
// an "e" part may follow, and a 5 that is the 30th digit (zeros right after "0." counted) rounds up, as Utf8Parser
// does for JsonElement.GetDecimal; decimal.Parse rounds a 5 followed by nothing but zeros to even, as Utf8Parser does
// with a 5 before the 30th digit (found by comparing with .NET 10 on random numbers). false when it is not such a number or does not fit
// a decimal. A port of Number.Parsing (TryParseNumber into a number buffer of 30 digits, then TryNumberToDecimal) of
// the .NET runtime.
func parseDecimal(s string, exponent bool) (string, bool) {
	const maxDigits = 30 // DecimalNumberBufferLength - 1
	var digits [maxDigits + 1]byte
	count, end, scale, lead := 0, 0, 0, 0 // lead: zeros after the point before the first digit
	negative, nonZero, fraction, any, nonZeroTail := false, false, false, false, false

	i := 0
	if i < len(s) && (s[i] == '-' || s[i] == '+') {
		negative = s[i] == '-'
		i++
	}
	for ; i < len(s); i++ {
		c := s[i]
		if c >= '0' && c <= '9' {
			any = true
			if c != '0' || nonZero {
				if count < maxDigits {
					digits[count] = c
					end = count + 1
				} else if c != '0' {
					nonZeroTail = true
				}
				if !fraction {
					scale++
				}
				count++
				nonZero = true
			} else if fraction {
				scale--
				lead++
			}
			continue
		}
		if c == '.' && !fraction {
			fraction = true
			continue
		}
		break
	}
	if !any {
		return "", false
	}
	if exponent && i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		negativeExp := false
		if i < len(s) && (s[i] == '-' || s[i] == '+') {
			negativeExp = s[i] == '-'
			i++
		}
		if i >= len(s) || s[i] < '0' || s[i] > '9' {
			return "", false
		}
		exp := 0
		for ; i < len(s) && s[i] >= '0' && s[i] <= '9'; i++ {
			if exp <= 1000 {
				exp = exp*10 + int(s[i]-'0')
				if exp > 1000 {
					exp = 9999
				}
			}
		}
		if negativeExp {
			exp = -exp
		}
		scale += exp
	}
	if i != len(s) {
		return "", false
	}
	digits[end] = 0

	halfUpAt := -1
	if exponent {
		halfUpAt = 29 - lead // Utf8Parser counts those zeros as digits
	}
	low, high, decimalScale, ok := numberToDecimal(digits[:end+1], scale, nonZeroTail, halfUpAt)
	if !ok {
		return "", false
	}
	return formatDecimal(low, high, decimalScale, negative), true
}

// numberToDecimal is Number.TryNumberToDecimal: the 96-bit coefficient (low, high) and the scale of the digits
// (ended by 0) with the decimal point at e. A 5 at halfUpAt or later rounds up whatever follows it (-1: never).
func numberToDecimal(digits []byte, e int, nonZeroTail bool, halfUpAt int) (low uint64, high uint32, scale int, ok bool) {
	const precision = 29
	p := 0
	c := digits[p]
	if c == 0 {
		return 0, 0, min(max(-e, 0), 28), true
	}
	if e > precision {
		return 0, 0, 0, false
	}

	for e > -28 {
		e--
		low *= 10
		low += uint64(c - '0')
		p++
		c = digits[p]
		if low >= ^uint64(0)/10 {
			break
		}
		if c == 0 {
			for e > 0 {
				e--
				low *= 10
				if low >= ^uint64(0)/10 {
					break
				}
			}
			break
		}
	}

	for (e > 0 || (c != 0 && e > -28)) &&
		(high < ^uint32(0)/10 || (high == ^uint32(0)/10 && (low < 0x99999999_99999999 || (low == 0x99999999_99999999 && c <= '5')))) {
		// multiply by 10
		tmpLow := uint64(uint32(low)) * 10
		tmp64 := uint64(uint32(low>>32))*10 + tmpLow>>32
		low = uint64(uint32(tmpLow)) + tmp64<<32
		high = uint32(tmp64>>32) + high*10
		if c != 0 {
			d := uint64(c - '0')
			low += d
			if low < d {
				high++
			}
			p++
			c = digits[p]
		}
		e--
	}

	if c >= '5' {
		round := true
		if c == '5' && low&1 == 0 && (halfUpAt < 0 || p < halfUpAt) {
			p++
			c = digits[p]
			zeroTail := !nonZeroTail
			for c != 0 && zeroTail {
				zeroTail = c == '0'
				p++
				c = digits[p]
			}
			round = !zeroTail
		}
		if round {
			low++
			if low == 0 {
				high++
				if high == 0 {
					low = 0x99999999_9999999A
					high = ^uint32(0) / 10
					e++
				}
			}
		}
	}

	if e > 0 {
		return 0, 0, 0, false
	}
	if e <= -precision {
		return 0, 0, precision - 1, true
	}
	return low, high, -e, true
}

// formatDecimal writes the coefficient with the scale as decimal.ToString(CultureInfo.InvariantCulture) does.
func formatDecimal(low uint64, high uint32, scale int, negative bool) string {
	// the 96-bit coefficient in decimal digits: divide (high, low) by 10 repeatedly
	var buf [40]byte
	n := len(buf)
	h, l := uint64(high), low
	for h != 0 || l != 0 {
		// (h * 2^64 + l) / 10 with h < 2^32
		hq, hr := h/10, h%10
		// hr * 2^64 + l: split l into two 32-bit halves
		mid := hr<<32 | l>>32
		mq, mr := mid/10, mid%10
		lo := mr<<32 | l&0xFFFFFFFF
		lq, lr := lo/10, lo%10
		h, l = hq, mq<<32|lq
		n--
		buf[n] = byte('0' + lr)
	}
	digits := string(buf[n:])
	if digits == "" {
		digits = "0"
	}
	if scale > 0 {
		if len(digits) <= scale {
			digits = zeros(scale-len(digits)+1) + digits
		}
		digits = digits[:len(digits)-scale] + "." + digits[len(digits)-scale:]
	}
	if negative && (low != 0 || high != 0) {
		return "-" + digits
	}
	return digits
}

func zeros(n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = '0'
	}
	return string(b)
}
