package utils

import "testing"

func TestReverseString(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		expect string
	}{
		{"normal case", "hello", "olleh"},
		{"empty string", "", ""},
		{"single character", "a", "a"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ReverseString(tt.input)
			if result != tt.expect {
				t.Errorf("ReverseString(%q) = %q, want %q", tt.input, result, tt.expect)
			}
		})
	}
}
