package follow

import (
	"encoding/json"

	"github.com/chrom-ar/chroma-cli/internal/channel"
)

// Records is the payload of a "records" push: records in the REST shape,
// oldest first, kept as raw JSON, and how many were left out before them.
type Records struct {
	Data    []json.RawMessage `json:"data"`
	Skipped int               `json:"skipped"`
}

// OnRecords is a channel.Options.OnPush that hands f each "records" push
// and ignores the rest (presence and the like). A payload that isn't
// records is dropped, as the next REST gap fill covers it.
func OnRecords(f func(Records)) func(channel.Push) {
	return func(p channel.Push) {
		if p.Event != "records" {
			return
		}
		var r Records
		if json.Unmarshal(p.Payload, &r) == nil {
			f(r)
		}
	}
}
