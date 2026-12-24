package mcpserver

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCallRejectsBadInput(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		tool string
		args string
		want string
	}{
		{name: "not json", tool: "get_output", args: "auth-tests", want: "must be a JSON object"},
		{name: "unknown tool", tool: "nope", want: "nope"},
		{name: "missing required argument", tool: "get_output", want: "agent"},
		{name: "unknown argument", tool: "get_output", args: `{"agent":"a","nope":1}`, want: "nope"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := Call(context.Background(), tc.tool, tc.args)
			require.ErrorContains(t, err, tc.want)
		})
	}
}
