package cli

import (
	"strings"
	"testing"

	"hyla/internal/proto"
)

func TestFactoryInvalidResourceCaps(t *testing.T) {
	for _, flag := range []string{"--max-memory-mb", "--max-cpu-percent"} {
		for _, value := range []string{"0", "invalid", "9999999999"} {
			if err := factoryCmd(nil, proto.State{}, []string{"start", flag, value}); err == nil || !strings.Contains(err.Error(), flag) {
				t.Fatalf("%s %s: %v", flag, value, err)
			}
		}
	}
}
