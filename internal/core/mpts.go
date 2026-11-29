package core

import (
	"fmt"
	"time"

	"github.com/bluenviron/mediamtx/internal/logger"
	"github.com/bluenviron/mediamtx/internal/metrics"
	"github.com/bluenviron/mediamtx/internal/mpts"
)

func (p *Core) createMPTSManagers() {
	if p.mptsManagers != nil || len(p.conf.MPTSInputs) == 0 {
		return
	}

	p.mptsManagers = make([]*mpts.Manager, 0, len(p.conf.MPTSInputs))

	for name, input := range p.conf.MPTSInputs {
		manager := &mpts.Manager{
			Config: mpts.ManagerConfig{
				Name:              name,
				Source:            input.Source,
				PathPrefix:        input.PathPrefix,
				SocketDirectory:   input.SocketDirectory,
				IncludeEncrypted:  input.IncludeEncrypted,
				ReadTimeout:       time.Duration(p.conf.ReadTimeout),
				UDPReadBufferSize: p.conf.UDPReadBufferSize,
				QueueSize:         input.QueueSize,
			},
			PathManager: &mptsPathManager{
				pm:   p.pathManager,
				core: p,
			},
			Logger: &logger.InlineWriter{
				Parent: p,
				Prefix: "[MPTS " + name + "]",
			},
		}

		err := manager.Start()
		if err != nil {
			p.Log(logger.Error, "unable to start MPTS input '%s': %v", name, err)
			continue
		}

		p.mptsManagers = append(p.mptsManagers, manager)
	}

	p.syncMPTSMetrics()
}

func (p *Core) closeMPTSManagers() {
	for _, manager := range p.mptsManagers {
		manager.Close()
	}

	p.mptsManagers = nil
	p.syncMPTSMetrics()
}

func (p *Core) syncMPTSMetrics() {
	if p.metrics == nil {
		return
	}

	managers := make([]metrics.MPTSManager, 0, len(p.mptsManagers))
	for _, manager := range p.mptsManagers {
		managers = append(managers, manager)
	}

	p.metrics.SetMPTSManagers(managers)
}

type mptsPathManager struct {
	pm   *pathManager
	core *Core
}

func (a *mptsPathManager) AddPath(name, source string) error {
	if a.pm == nil {
		return fmt.Errorf("path manager is not available")
	}

	c := a.core.apiConfigSnapshot()

	pathConf, err := c.NewExternalPath(name, source, a.core)
	if err != nil {
		return err
	}
	return a.pm.AddExternalPath(name, pathConf)
}

func (a *mptsPathManager) RemovePath(name string) error {
	if a.pm == nil {
		return fmt.Errorf("path manager is not available")
	}

	return a.pm.RemoveExternalPath(name)
}
