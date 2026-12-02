package app

import "testing"

func TestParseMemoryLimit(t *testing.T) {
	tests := []struct {
		raw   string
		want  int64
		errIs bool
	}{
		{"", 0, false},
		{"   ", 0, false},
		{"0", 0, false},
		{"512MiB", 512 << 20, false},
		{"1.5GiB", int64(1.5 * float64(1<<30)), false},
		{"2048", 2048, false},
		{"2k", 2 << 10, false},
		{"-1MiB", 0, true},
		{"garbage", 0, true},
		{"5quux", 0, true},
	}
	for _, tc := range tests {
		got, err := ParseMemoryLimit(tc.raw)
		if tc.errIs {
			if err == nil {
				t.Errorf("ParseMemoryLimit(%q) = %d, want an error", tc.raw, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseMemoryLimit(%q) error = %v", tc.raw, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ParseMemoryLimit(%q) = %d, want %d", tc.raw, got, tc.want)
		}
	}
}

func TestParseMemoryLimitRejectsOverflow(t *testing.T) {
	if _, err := ParseMemoryLimit("99999999999999999999999GiB"); err == nil {
		t.Fatal("overflow was accepted")
	}
}

func TestApplyMemoryLimit(t *testing.T) {
	if err := ApplyMemoryLimit(""); err != nil {
		t.Fatalf("empty value errored: %v", err)
	}
	if err := ApplyMemoryLimit("not-a-limit"); err == nil {
		t.Fatal("invalid value was accepted")
	}
}
