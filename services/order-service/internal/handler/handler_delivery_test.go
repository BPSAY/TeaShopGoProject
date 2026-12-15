package handler

import "testing"

// TestNormalizeDelivery covers the delivery validation used by the checkout flow:
// pickup needs no address, courier/express require one, the method defaults to
// courier, and unknown methods are rejected with a clear message.
func TestNormalizeDelivery(t *testing.T) {
	type out struct {
		addr, method, errMsg string
	}
	cases := []struct {
		name       string
		inAddr     string
		inMethod   string
		wantAddr   string
		wantMethod string
		wantErr    bool
	}{
		{"pickup no address", "", "pickup", "TeaShop store pickup", "pickup", false},
		{"pickup with address", "1 Tea St", "pickup", "1 Tea St", "pickup", false},
		{"courier with address", "12 Leaf Rd", "courier", "12 Leaf Rd", "courier", false},
		{"courier trims spaces", "  12 Leaf Rd  ", "courier", "12 Leaf Rd", "courier", false},
		{"express with address", "5 Oolong Ave", "express", "5 Oolong Ave", "express", false},
		{"default method is courier", "3 Green Way", "", "3 Green Way", "courier", false},
		{"courier missing address", "", "courier", "", "", true},
		{"express missing address", "   ", "express", "", "", true},
		{"unknown method", "x", "drone", "", "", true},
	}
	for _, c := range cases {
		addr, method, errMsg := normalizeDelivery(c.inAddr, c.inMethod)
		if c.wantErr {
			if errMsg == "" {
				t.Errorf("%s: expected an error message", c.name)
			}
			continue
		}
		if errMsg != "" {
			t.Errorf("%s: unexpected error %q", c.name, errMsg)
		}
		if addr != c.wantAddr || method != c.wantMethod {
			t.Errorf("%s: got (%q,%q), want (%q,%q)", c.name, addr, method, c.wantAddr, c.wantMethod)
		}
	}
}
