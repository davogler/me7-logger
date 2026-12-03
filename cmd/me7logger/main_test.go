package main

import "testing"

func TestParseSession(t *testing.T) {
	for _, tc := range []struct {
		in      string
		want    byte
		wantErr bool
	}{
		{"", 0, false},
		{"0x86", 0x86, false},
		{"134", 134, false},
		{"0x100", 0, true},
		{"nope", 0, true},
	} {
		got, err := parseSession(tc.in)
		if (err != nil) != tc.wantErr || got != tc.want {
			t.Errorf("parseSession(%q) = %#x, %v; want %#x, err=%v", tc.in, got, err, tc.want, tc.wantErr)
		}
	}
}
