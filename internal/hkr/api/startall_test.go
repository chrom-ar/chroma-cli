package api

import (
	"encoding/json"
	"testing"
)

// A started scan keeps its domain's name, which Scan's own decoding
// would drop.
func TestStartedScanKeepsDomain(t *testing.T) {
	var r StartAll
	if err := json.Unmarshal([]byte(`{"started":[{"id":"RunScn7Kq2Xp","number":3,"status":"pending","domain_id":"DomShop7Kq2X","domain":"Shop"}],"skipped":[]}`), &r); err != nil {
		t.Fatal(err)
	}
	s := r.Started[0]
	if s.Domain != "Shop" || s.DomainID != "DomShop7Kq2X" || s.Number != 3 || len(s.Raw) == 0 {
		t.Errorf("started = %+v", s)
	}
}
