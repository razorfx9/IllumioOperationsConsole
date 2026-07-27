//go:build !windows

package gui

import "errors"

func protectData([]byte) ([]byte, error) {
	return nil, errors.New("the portable credential vault requires Windows DPAPI")
}

func unprotectData([]byte) ([]byte, error) {
	return nil, errors.New("the portable credential vault requires Windows DPAPI")
}
