package proc

import (
	"errors"
	"os/exec"
)

func RunOf(*exec.Cmd) error { return errors.ErrUnsupported }

func OutputOf(*exec.Cmd) ([]byte, error) { return nil, errors.ErrUnsupported }

func CombinedOutputOf(*exec.Cmd) ([]byte, error) { return nil, errors.ErrUnsupported }
