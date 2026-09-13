package config

import "github.com/zalando/go-keyring"

// keyring service / user under which the API token is stored.
const (
	keyringService = AppName
	keyringUser    = "api-token"
)

// TokenFromKeyring returns the API token stored in the OS keyring, or "" if
// none is set or the keyring backend is unavailable.
func TokenFromKeyring() string {
	t, err := keyring.Get(keyringService, keyringUser)
	if err != nil {
		return ""
	}
	return t
}

// StoreToken saves the API token in the OS keyring.
func StoreToken(token string) error {
	return keyring.Set(keyringService, keyringUser, token)
}

// DeleteToken removes the stored API token from the OS keyring.
func DeleteToken() error {
	return keyring.Delete(keyringService, keyringUser)
}
