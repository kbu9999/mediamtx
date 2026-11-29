package core

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bluenviron/mediamtx/internal/conf"
	"github.com/bluenviron/mediamtx/internal/defs"
	"github.com/bluenviron/mediamtx/internal/test"
)

func TestPathManagerExternalPath(t *testing.T) {
	c, _, err := conf.Load("", nil, nil)
	require.NoError(t, err)

	socketPath := filepath.Join(t.TempDir(), "mpts-1.sock")
	pathConf, err := c.NewExternalPath("mpts/1", "unix+mpegts://"+socketPath, nil)
	require.NoError(t, err)

	pm := &pathManager{
		authManager: test.NilAuthManager,
		pathConfs:   map[string]*conf.Path{},
		parent:      test.NilLogger,
	}
	pm.initialize()
	defer pm.close()

	require.NoError(t, pm.AddExternalPath("mpts/1", pathConf))

	res, err := pm.FindPathConf(defs.PathFindPathConfReq{
		AccessRequest: defs.PathAccessRequest{
			Name: "mpts/1",
		},
	})
	require.NoError(t, err)
	require.Equal(t, pathConf, res.Conf)

	list, err := pm.APIPathsList()
	require.NoError(t, err)
	require.Len(t, list.Items, 1)

	pm.ReloadPathConfs(map[string]*conf.Path{})
	time.Sleep(100 * time.Millisecond)

	list, err = pm.APIPathsList()
	require.NoError(t, err)
	require.Len(t, list.Items, 1)

	require.NoError(t, pm.RemoveExternalPath("mpts/1"))

	time.Sleep(100 * time.Millisecond)

	list, err = pm.APIPathsList()
	require.NoError(t, err)
	require.Empty(t, list.Items)

	os.Remove(socketPath)
}
