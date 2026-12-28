package mediamanage

import "errors"

// The app runs on Linux; this only lets the package build elsewhere.
func freeSpace(string) (int64, error) { return 0, errors.New("not supported") }
