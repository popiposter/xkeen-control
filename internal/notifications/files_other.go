//go:build !linux

package notifications

import "os"

func lockQualityReceipt(string) (func(), error)   { return nil, Error("authority-unavailable") }
func rootOwned(os.FileInfo) bool                  { return true }
func openAuthority(path string) (*os.File, error) { return os.Open(path) }
