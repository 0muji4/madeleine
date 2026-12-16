// Package proto_test checks that the Go and TypeScript generated code can read and write the same binary.
package proto_test

import (
	"flag"
	"os"
	"path/filepath"
	"testing"

	"google.golang.org/protobuf/proto"

	madeleinev1 "github.com/0muji4/madeleine/internal/gen/madeleine/v1"
)

var update = flag.Bool("update", false, "write want() serialized by Go to testdata/collect_request_go.binpb")

// want is the message that the Go and TypeScript tests share.
// Keep it equal to want in sdk/web/src/format_test.ts.
func want() *madeleinev1.CollectRequest {
	return &madeleinev1.CollectRequest{
		SentAtMs: 1797160920000,
		Events: []*madeleinev1.Event{{
			EventId: "7c9e6679-7425-40de-944b-e07fc1f90ae7",
			Name:    "add_to_cart",
			Params: map[string]*madeleinev1.Value{
				"item_id":  {Kind: &madeleinev1.Value_StringValue{StringValue: "123"}},
				"price":    {Kind: &madeleinev1.Value_IntValue{IntValue: 2980}},
				"discount": {Kind: &madeleinev1.Value_DoubleValue{DoubleValue: 0.1}},
				"gift":     {Kind: &madeleinev1.Value_BoolValue{BoolValue: true}},
			},
			Url:          "/items/123",
			OccurredAtMs: 1797160695000,
		}},
	}
}

func TestDecodeFixtures(t *testing.T) {
	if *update {
		b, err := proto.Marshal(want())
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join("testdata", "collect_request_go.binpb"), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Protocol Buffers does not define the order in which map entries are serialized,
	// so compare the deserialized results instead of the bytes.
	for _, name := range []string{"collect_request_go.binpb", "collect_request_ts.binpb"} {
		t.Run(name, func(t *testing.T) {
			b, err := os.ReadFile(filepath.Join("testdata", name))
			if err != nil {
				t.Fatal(err)
			}
			got := &madeleinev1.CollectRequest{}
			if err := proto.Unmarshal(b, got); err != nil {
				t.Fatal(err)
			}
			if !proto.Equal(got, want()) {
				t.Errorf("got %v, want %v", got, want())
			}
		})
	}
}
