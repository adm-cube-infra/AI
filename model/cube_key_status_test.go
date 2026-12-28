package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
)

func TestCubeKeyStatusIntervals(t *testing.T) {
	s := CubeKeySnapshot{through: 30}
	if err := common.Unmarshal([]byte(`[{"after":10,"through":20,"reason":"revoked"},{"after":20,"through":30,"reason":"disabled"}]`), &s.reasons); err != nil {
		t.Fatal(err)
	}
	for created, want := range map[int64]string{10: "invalidated", 11: "revoked", 20: "revoked", 21: "disabled", 30: "disabled", 31: ""} {
		if got := s.Status(created); got != want {
			t.Errorf("created %d: got %q, want %q", created, got, want)
		}
	}
	if (CubeKeySnapshot{unknown: true}).Status(1) != "unknown" || (CubeKeySnapshot{}).Status(1) != "" {
		t.Fatal("unknown and local status must be distinct")
	}
}
