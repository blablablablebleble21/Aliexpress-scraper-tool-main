package search

import "testing"

func TestTOPSignatureIsStable(t *testing.T) {
	params := map[string]string{"method": "example", "app_key": "123", "v": "2.0"}
	first := signTOP(params, "secret")
	second := signTOP(params, "secret")
	if first == "" || first != second {
		t.Fatalf("unexpected signature %q / %q", first, second)
	}
}
