//go:build !windows

package plugin

type jobObject struct{}

func newKillOnCloseJob() (*jobObject, error) { return &jobObject{}, nil }
func (j *jobObject) assign(pid int) error    { return nil }
func (j *jobObject) close()                  {}
