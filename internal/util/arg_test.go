package util

import (
	"flag"
	"github.com/stretchr/testify/require"
	"os"
	"testing"
)

func TestBooleanFlagKeepsFirstWorkflowArgument(t *testing.T) {
	flags, args := flag.CommandLine, os.Args
	defer func() { flag.CommandLine, os.Args = flags, args }()
	flag.CommandLine = flag.NewFlagSet("endly", flag.ContinueOnError)
	flag.Bool("compact", false, "")
	flag.String("r", "", "")
	for _, option := range []string{"-compact", "--compact", "-compact=true", "-compact=false"} {
		os.Args = []string{"endly", "-r", "run.yaml", option, "planOnly=true", "workers=8"}
		got, err := GetArguments()
		require.NoError(t, err)
		require.Equal(t, map[string]interface{}{"planOnly": "true", "workers": "8"}, got)
	}
}
