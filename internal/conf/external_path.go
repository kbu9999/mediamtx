package conf

import (
	"github.com/bluenviron/mediamtx/internal/logger"
)

// NewExternalPath creates a path configuration that is not part of the configuration file.
func (conf *Conf) NewExternalPath(name string, source string, l logger.Writer) (*Path, error) {
	optional := NewOptionalPath()
	optional.SetSource(source)

	pconf := newPath(&conf.PathDefaults, optional)

	err := pconf.validate(conf, name, l)
	if err != nil {
		return nil, err
	}

	return pconf, nil
}
