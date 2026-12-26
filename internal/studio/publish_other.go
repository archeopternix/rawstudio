//go:build !windows

package studio

import "os"

func publish(from, to string) error {
	return os.Link(from, to)
}
