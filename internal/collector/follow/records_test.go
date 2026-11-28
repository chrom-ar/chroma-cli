package follow_test

import (
	"encoding/json"
	"testing"

	"github.com/chrom-ar/chroma-cli/internal/channel"
	"github.com/chrom-ar/chroma-cli/internal/collector/follow"
)

func TestOnRecordsTakesOnlyRecordsPushes(t *testing.T) {
	var got []follow.Records
	on := follow.OnRecords(func(r follow.Records) { got = append(got, r) })
	on(channel.Push{Event: "records", Payload: json.RawMessage(`{"data":[{"id":"1"}]}`)})
	on(channel.Push{Event: "presence_diff", Payload: json.RawMessage(`{}`)})
	on(channel.Push{Event: "records", Payload: json.RawMessage(`not json`)})
	on(channel.Push{Event: "records", Payload: json.RawMessage(`{"data":[{"id":"2"},{"id":"3"}],"skipped":120}`)})

	want := []struct {
		data    string
		skipped int
	}{{`[{"id":"1"}]`, 0}, {`[{"id":"2"},{"id":"3"}]`, 120}}
	if len(got) != len(want) {
		t.Fatalf("got %d records pushes, want %d", len(got), len(want))
	}
	for i, w := range want {
		data, _ := json.Marshal(got[i].Data)
		if string(data) != w.data || got[i].Skipped != w.skipped {
			t.Errorf("records[%d] = %s skipped %d, want %s skipped %d", i, data, got[i].Skipped, w.data, w.skipped)
		}
	}
}
