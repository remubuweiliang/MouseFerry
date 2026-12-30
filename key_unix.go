//go:build !windows

package main

// macOS 的身份文件位于用户独占目录，权限为 0600。
func protectKey(key []byte) ([]byte, error)   { return key, nil }
func unprotectKey(key []byte) ([]byte, error) { return key, nil }
