//go:build !darwin && !windows

package credential

const primaryStore = StoreFile

func osKeychain(string) (bool, error) { return false, nil }
