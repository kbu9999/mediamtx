package core

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestMPTSInput(t *testing.T) {
	fixture, err := filepath.Abs(filepath.Join("testdata", "mpts.ts"))
	require.NoError(t, err)

	config := "rtsp: no\n" +
		"rtmp: no\n" +
		"hls: yes\n" +
		"hlsAddress: 127.0.0.1:0\n" +
		"hlsAlwaysRemux: yes\n" +
		"webrtc: no\n" +
		"srt: no\n" +
		"moq: no\n" +
		"api: no\n" +
		"metrics: no\n" +
		"pprof: no\n" +
		"playback: no\n" +
		"mptsInputs:\n" +
		"  test:\n" +
		"    source: file://" + fixture + "\n" +
		"    pathPrefix: test\n" +
		"    socketDirectory: " + t.TempDir() + "\n" +
		"    queueSize: 64\n"

	p, ok := newInstance(t, config)
	require.True(t, ok)
	t.Cleanup(p.Close)

	require.Eventually(t, func() bool {
		data, err := p.pathManager.APIPathsList()
		if err != nil {
			return false
		}

		var one, two bool
		for _, item := range data.Items {
			switch item.Name {
			case "test/1":
				one = true
			case "test/2":
				two = true
			}
		}

		return one && two
	}, 10*time.Second, 50*time.Millisecond)

	require.Eventually(t, func() bool {
		pa, err := p.pathManager.APIPathsGet("test/1")
		return err == nil && pa.Ready
	}, 10*time.Second, 50*time.Millisecond)

	require.Eventually(t, func() bool {
		_, err := p.hlsServer.APIMuxersGet("test/1")
		return err == nil
	}, 10*time.Second, 50*time.Millisecond)
}
