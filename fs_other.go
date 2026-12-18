//go:build !linux

package nbeat

func available(_ string) *int64 { return nil }
