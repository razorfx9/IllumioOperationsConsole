//go:build windows

package gui

import (
	"fmt"
	"syscall"
	"unsafe"
)

const cryptProtectUIForbidden = 0x1

type dataBlob struct {
	length uint32
	data   *byte
}

var (
	crypt32DLL         = syscall.NewLazyDLL("crypt32.dll")
	kernel32DLL        = syscall.NewLazyDLL("kernel32.dll")
	cryptProtectData   = crypt32DLL.NewProc("CryptProtectData")
	cryptUnprotectData = crypt32DLL.NewProc("CryptUnprotectData")
	localFree          = kernel32DLL.NewProc("LocalFree")
)

func protectData(plain []byte) ([]byte, error) {
	input := bytesToBlob(plain)
	var output dataBlob
	description, _ := syscall.UTF16PtrFromString("Illumio Operations Console vault")
	result, _, callErr := cryptProtectData.Call(
		uintptr(unsafe.Pointer(&input)), uintptr(unsafe.Pointer(description)), 0, 0, 0,
		cryptProtectUIForbidden, uintptr(unsafe.Pointer(&output)),
	)
	if result == 0 {
		return nil, fmt.Errorf("DPAPI encrypt vault: %w", callErr)
	}
	defer localFree.Call(uintptr(unsafe.Pointer(output.data)))
	return blobBytes(output), nil
}

func unprotectData(cipher []byte) ([]byte, error) {
	input := bytesToBlob(cipher)
	var output dataBlob
	result, _, callErr := cryptUnprotectData.Call(
		uintptr(unsafe.Pointer(&input)), 0, 0, 0, 0,
		cryptProtectUIForbidden, uintptr(unsafe.Pointer(&output)),
	)
	if result == 0 {
		return nil, fmt.Errorf("DPAPI decrypt vault for the current Windows user: %w", callErr)
	}
	defer localFree.Call(uintptr(unsafe.Pointer(output.data)))
	return blobBytes(output), nil
}

func bytesToBlob(value []byte) dataBlob {
	if len(value) == 0 {
		return dataBlob{}
	}
	return dataBlob{length: uint32(len(value)), data: &value[0]}
}

func blobBytes(blob dataBlob) []byte {
	if blob.length == 0 || blob.data == nil {
		return nil
	}
	view := unsafe.Slice(blob.data, int(blob.length))
	result := make([]byte, len(view))
	copy(result, view)
	return result
}
