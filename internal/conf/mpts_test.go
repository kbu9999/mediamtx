package conf_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bluenviron/mediamtx/internal/conf"
)

func TestMPTSInputs(t *testing.T) {
	c, _, err := conf.Load(createTempFile(t, []byte(
		"mptsInputs:\n"+
			"  arsat2:\n"+
			"    source: udp://239.0.0.1:1234\n")), nil, nil)
	require.NoError(t, err)

	input := c.MPTSInputs["arsat2"]
	require.NotNil(t, input)
	require.Equal(t, "arsat2", input.PathPrefix)
	require.Equal(t, 256, input.QueueSize)
	require.False(t, input.IncludeEncrypted)
}

func TestMPTSInputsInvalidSource(t *testing.T) {
	_, _, err := conf.Load(createTempFile(t, []byte(
		"mptsInputs:\n"+
			"  arsat2:\n"+
			"    source: http://example.com\n")), nil, nil)
	require.Error(t, err)
}

func TestNewExternalPath(t *testing.T) {
	c, _, err := conf.Load("", nil, nil)
	require.NoError(t, err)

	pconf, err := c.NewExternalPath("mpts/1", "unix+mpegts:///tmp/mpts-1.sock", nil)
	require.NoError(t, err)
	require.Equal(t, "mpts/1", pconf.Name)
	require.Equal(t, "unix+mpegts:///tmp/mpts-1.sock", pconf.Source)
}
