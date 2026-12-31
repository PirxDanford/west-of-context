package localbridge

import "github.com/zalando/go-keyring"

type SystemStore struct{}

func (SystemStore) Get(service, user string) (string, error) {
	return keyring.Get(service, user)
}

func (SystemStore) Set(service, user, secret string) error {
	return keyring.Set(service, user, secret)
}

func (SystemStore) Delete(service, user string) error {
	return keyring.Delete(service, user)
}
