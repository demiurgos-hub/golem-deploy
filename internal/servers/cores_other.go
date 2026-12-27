//go:build !linux

package servers

import "errors"

func hostCores() ([][]int, error) {
	return nil, errors.New("dedicated Worker cores require a Linux host")
}
