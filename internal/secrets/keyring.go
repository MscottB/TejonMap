package secrets

import "github.com/zalando/go-keyring"

// Keyring abstracts OS credential storage (Windows Credential Manager via go-keyring).
type Keyring interface {
	Set(service, user, secret string) error
	Get(service, user string) (string, error)
	Delete(service, user string) error
}

type osKeyring struct{}

// NewOSKeyring returns a Keyring backed by the native OS credential manager.
func NewOSKeyring() Keyring {
	return osKeyring{}
}

func (osKeyring) Set(service, user, secret string) error {
	return keyring.Set(service, user, secret)
}

func (osKeyring) Get(service, user string) (string, error) {
	return keyring.Get(service, user)
}

func (osKeyring) Delete(service, user string) error {
	return keyring.Delete(service, user)
}
