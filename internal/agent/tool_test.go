package agent

import "testing"

func TestArgsAcceptQuotedNumbersAndBools(t *testing.T) {
	type in struct {
		Query string `json:"query"`
		Limit int    `json:"limit"`
		Done  bool   `json:"done"`
	}
	got, err := args[in]([]byte(`{"query":"2026","limit":"8","done":"true"}`))
	if err != nil || got.Query != "2026" || got.Limit != 8 || !got.Done {
		t.Fatalf("got %+v, %v", got, err)
	}
	if got, err := args[in]([]byte(`{"query":"x","limit":""}`)); err != nil || got.Limit != 0 {
		t.Fatalf("empty number: %+v, %v", got, err)
	}
	if _, err := args[in]([]byte(`{"limit":"lots"}`)); err == nil {
		t.Fatal("nonsense number must still fail")
	}
}
