package handler

import "testing"

func TestCanTransition(t *testing.T) {
	valid := [][2]string{
		{"new", "paid"},
		{"new", "cancelled"},
		{"paid", "processing"},
		{"paid", "cancelled"},
		{"processing", "shipped"},
		{"shipped", "delivered"},
	}
	for _, tc := range valid {
		if !canTransition(tc[0], tc[1]) {
			t.Errorf("canTransition(%q, %q) = false, want true", tc[0], tc[1])
		}
	}
	invalid := [][2]string{
		{"new", "processing"},
		{"new", "shipped"},
		{"delivered", "cancelled"},
		{"cancelled", "new"},
		{"cancelled", "paid"},
		{"paid", "new"},
		{"shipped", "cancelled"},
		{"processing", "cancelled"},
	}
	for _, tc := range invalid {
		if canTransition(tc[0], tc[1]) {
			t.Errorf("canTransition(%q, %q) = true, want false", tc[0], tc[1])
		}
	}
}
