package cli

import (
	"io"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/term"
)

func TestRendererColumnsRedirected(t *testing.T) {
	reader, writer, err := os.Pipe()
	require.NoError(t, err)
	defer reader.Close()
	defer writer.Close()

	for _, out := range []io.Writer{io.Discard, writer} {
		r := NewRenderer(out, 0)
		require.Nil(t, r.terminal)
		require.Equal(t, 120, r.Columns())
		require.Equal(t, 160, NewRenderer(out, 160).Columns())
	}
}

func TestRendererColumnsTerminal(t *testing.T) {
	file, err := os.OpenFile("/dev/tty", os.O_WRONLY, 0)
	if err != nil {
		t.Skip("no controlling terminal")
	}
	defer file.Close()
	width, _, err := term.GetSize(int(file.Fd()))
	require.NoError(t, err)
	r := NewRenderer(file, 1)
	require.Same(t, file, r.terminal)
	require.Equal(t, max(1, width), r.Columns())
	require.Equal(t, width+1, NewRenderer(file, width+1).Columns())
	require.NoError(t, file.Close())
	require.Equal(t, 1, r.Columns())
}

func BenchmarkRendererColumns(b *testing.B) {
	file, err := os.CreateTemp(b.TempDir(), "output")
	if err != nil {
		b.Fatal(err)
	}
	defer file.Close()
	r := NewRenderer(file, 120)
	b.ReportAllocs()
	for b.Loop() {
		r.Columns()
	}
}

func BenchmarkRendererFormatMessage(b *testing.B) {
	r := &Runner{Renderer: NewRenderer(io.Discard, 120), Style: NewStyle()}
	b.ReportAllocs()
	for b.Loop() {
		r.formatMessage("run", messageTypeAction, "exercise", messageTypeAction, "workflow.run")
	}
}
