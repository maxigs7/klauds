package credential

const primaryStore = StoreCredMan

func osKeychain(string) (bool, error) { return false, nil }
