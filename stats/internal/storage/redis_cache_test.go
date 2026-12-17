package storage

import (
	"reflect"
	"testing"
)

func TestCacheKeys(t *testing.T) {
	if got := overviewCacheKey("1"); got != "stats:overview:1" {
		t.Fatalf("overview key = %q", got)
	}
	if got := recordsCacheKey("42"); got != "stats:records:42" {
		t.Fatalf("records key = %q", got)
	}
}

func TestCacheValueRoundTrip(t *testing.T) {
	original := Overview{UserID: "1", TotalWorkouts: 5, TotalSets: 18, TotalVolume: 1250.75}
	encoded, err := encodeCacheValue(original)
	if err != nil {
		t.Fatal(err)
	}
	var decoded Overview
	if err := decodeCacheValue(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(decoded, original) {
		t.Fatalf("round trip = %#v, want %#v", decoded, original)
	}
}

func TestDecodeCacheValueRejectsInvalidJSON(t *testing.T) {
	var target Overview
	if err := decodeCacheValue([]byte("not-json"), &target); err == nil {
		t.Fatal("expected JSON decoding error")
	}
}
