//go:build !linux && !windows

package nbeat

func available(_ string) *int64 { return nil }
