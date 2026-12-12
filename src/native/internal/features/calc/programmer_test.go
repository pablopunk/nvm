package calc

import "testing"

func TestProgrammerLiteralsAndBitwiseOperators(t *testing.T) {
	checkRawCases(t, newTestCalculator(testNow), []rawCase{
		{"0xff", ""},
		{"0xff + 1", "256"},
		{"0b1010 + 0b0101", "15"},
		{"0o17 * 2", "30"},
		{"0XFF & 0x0f", "15"},
		{"0xf0 | 0x0f", "255"},
		{"6 xor 3", "5"},
		{"6 XOR 3", "5"},
		{"~0", "-1"},
		{"~0xff & 0xffff", "65280"},
		{"1 << 10", "1024"},
		{"1024 >> 3", "128"},
		{"1 << 4 | 1", "17"},
		{"2 + 3 << 1", "10"},
		{"6 & 3 | 8", "10"},
		{"0xFFFFFFFFFFFF + 1", "281474976710656"},
		{"0xffffffffffffffff", ""},
		{"1 << 64", ""},
		{"1 << -1", ""},
		{"0xfg", ""},
		{"0x", ""},
		{"1 <", ""},
		{"0xff / 2", "127.5"},
		{"= 0xff", "255"},
	})
}

func TestIntegerMathRefusesWhatFloat64CannotHoldExactly(t *testing.T) {
	checkRawCases(t, newTestCalculator(testNow), []rawCase{
		{"0x1FFFFFFFFFFFFF + 0", "9007199254740991"},
		{"0xFFFFFFFFFFFFFFF + 0", ""},
		{"0x20000000000000 + 0", ""},
		{"0x1FFFFFFFFFFFFF + 1", ""},
		{"1 << 52", "4503599627370496"},
		{"1 << 53", ""},
		{"1 << 63", ""},
		{"1 << 62 << 2", ""},
		{"-1 << 60", ""},
		{"3.7 & 1", ""},
		{"1 | 0.5", ""},
		{"~0.5", ""},
		{"1 << 1.5", ""},
		{"0xffffffffffffffff in hex", ""},
		{"9007199254740991 in hex", "0x1fffffffffffff"},
	})
}

func TestBitwiseOperatorsLeaveNormalMathAlone(t *testing.T) {
	checkRawCases(t, newTestCalculator(testNow), []rawCase{
		{"2^10", "1024"},
		{"2 + 3 * 4", "14"},
		{"1.5 & 2", ""},
		{"123456789012345 + 1", "123456789012000"},
	})
}

func TestBaseConversionQueries(t *testing.T) {
	checkRawCases(t, newTestCalculator(testNow), []rawCase{
		{"255 in hex", "0xff"},
		{"255 to bin", "0b11111111"},
		{"255 as octal", "0o377"},
		{"0xff in dec", "255"},
		{"0b1010 to decimal", "10"},
		{"convert 255 to hexadecimal", "0xff"},
		{"16 * 16 in hex", "0x100"},
		{"-255 in hex", "-0xff"},
		{"1.5 in hex", ""},
		{"abc in hex", ""},
	})
	checkDisplayCases(t, newTestCalculator(testNow), []displayCase{
		{"255 in hex", "0xFF"},
		{"255 in dec", "255"},
		{"4096 in dec", "4,096"},
		{"65535 & 0xff", "255"},
	})
}

func TestProgrammerResultsListTheOtherBases(t *testing.T) {
	c := newTestCalculator(testNow)
	got, ok := c.Evaluate("0xff + 1")
	if !ok {
		t.Fatal("no result")
	}
	want := map[string]string{"Hexadecimal": "0x100", "Binary": "0b0001 0000 0000", "Octal": "0o400"}
	for _, line := range got.Detail {
		if expected, has := want[line.Label]; has {
			if line.Value != expected {
				t.Errorf("%s = %q, want %q", line.Label, line.Value, expected)
			}
			delete(want, line.Label)
		}
	}
	if len(want) != 0 {
		t.Errorf("detail lines %+v lack %v", got.Detail, want)
	}
	negative, _ := c.Evaluate("~0")
	found := false
	for _, line := range negative.Detail {
		found = found || (line.Label == "Two's complement (64-bit)" && line.Value == "0xFFFFFFFFFFFFFFFF")
	}
	if !found {
		t.Errorf("~0 detail %+v lacks the two's complement", negative.Detail)
	}
	plain, _ := c.Evaluate("1 + 2")
	for _, line := range plain.Detail {
		if line.Label == "Hexadecimal" {
			t.Errorf("plain arithmetic lists bases: %+v", plain.Detail)
		}
	}
	converted, _ := c.Evaluate("255 in hex")
	if converted.Kind != KindBase || converted.SwapQuery != "0xff in dec" || converted.Value != 255 {
		t.Errorf("255 in hex = %+v", converted)
	}
}
