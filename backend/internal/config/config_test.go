package config

import "testing"

func TestParseOriginsUsesLocalDefaults(t *testing.T) {
	got := ParseOrigins("")
	if len(got) != len(DefaultCORSOrigins) {
		t.Fatalf("len = %d, want %d", len(got), len(DefaultCORSOrigins))
	}
	if got[0] != "http://localhost:5173" {
		t.Fatalf("first origin = %s", got[0])
	}
}

func TestParseOriginsDropsWildcardAndDuplicates(t *testing.T) {
	got := ParseOrigins(" https://console.example.com/, *, https://console.example.com ")
	if len(got) != 1 || got[0] != "https://console.example.com" {
		t.Fatalf("origins = %#v", got)
	}
}
