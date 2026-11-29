package conf

import (
	"fmt"
	"strings"
)

// MPTSInput is a multi-program MPEG-TS input.
type MPTSInput struct {
	Source           string `json:"source"`
	PathPrefix       string `json:"pathPrefix"`
	SocketDirectory  string `json:"socketDirectory"`
	IncludeEncrypted bool   `json:"includeEncrypted"`
	QueueSize        int    `json:"queueSize"`
}

func (input *MPTSInput) setDefaults(name string) {
	if input.PathPrefix == "" {
		input.PathPrefix = name
	}

	if input.QueueSize == 0 {
		input.QueueSize = 256
	}
}

func (input *MPTSInput) validate(name string) error {
	if input.Source == "" {
		return fmt.Errorf("mpts input '%s': 'source' is empty", name)
	}

	if !strings.HasPrefix(input.Source, "udp://") &&
		!strings.HasPrefix(input.Source, "file://") {
		return fmt.Errorf("mpts input '%s': source must start with 'udp://' or 'file://'", name)
	}

	if input.QueueSize <= 0 {
		return fmt.Errorf("mpts input '%s': 'queueSize' must be greater than zero", name)
	}

	return nil
}
