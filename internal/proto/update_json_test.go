package proto

import (
	"encoding/json"
	"testing"
)

// TestUpdateCheckJSON checks the wire shape `hyla update --json` prints:
// the CLI hands a decoded UpdateCheck to the encoder, so its tags are the
// contract.
func TestUpdateCheckJSON(t *testing.T) {
	b, err := json.Marshal(UpdateCheck{Version: "3.52.0", Installed: true})
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"version":"3.52.0","installed":true}` {
		t.Fatalf("json = %s", b)
	}
	var back UpdateCheck
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if back.Version != "3.52.0" || !back.Installed {
		t.Fatalf("round trip = %+v", back)
	}
}
