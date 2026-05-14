package s21account

import (
	"context"
	"errors"
	"sort"
	"sync"
)

// memStore is an in-memory Store implementation for tests. Mirrors what
// each bot's memstore does, but lives in this package so the package's
// tests don't depend on either bot.
type memStore struct {
	mu   sync.Mutex
	rows map[int64]S21Account
}

func newMemStore() *memStore { return &memStore{rows: map[int64]S21Account{}} }

func (s *memStore) Get(_ context.Context, tid int64) (S21Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.rows[tid]
	if !ok {
		return S21Account{}, ErrNotFound
	}
	return a, nil
}

func (s *memStore) List(_ context.Context) ([]S21Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]S21Account, 0, len(s.rows))
	for _, a := range s.rows {
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.Before(out[j].CreatedAt)
		}
		return out[i].TelegramID < out[j].TelegramID
	})
	return out, nil
}

func (s *memStore) Upsert(_ context.Context, a S21Account) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, ok := s.rows[a.TelegramID]; ok && a.CreatedAt.IsZero() {
		a.CreatedAt = existing.CreatedAt
	}
	s.rows[a.TelegramID] = a
	return nil
}

func (s *memStore) Delete(_ context.Context, tid int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.rows, tid)
	return nil
}

// reverseCipher is a trivial Cipher for tests. The "encrypted" form is the
// plaintext reversed; correctness only requires Encrypt and Decrypt to be
// inverses.
type reverseCipher struct{}

func (reverseCipher) Encrypt(s string) (string, error) { return reverse(s), nil }
func (reverseCipher) Decrypt(s string) (string, error) { return reverse(s), nil }
func reverse(s string) string {
	r := []rune(s)
	for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
		r[i], r[j] = r[j], r[i]
	}
	return string(r)
}

// fakeS21 is a programmable S21Client for tests. accept[login]=password
// makes Authenticate(login, password) succeed; everything else returns
// ErrInvalidCredentials. transientErr can be set to force an
// ErrAuthUnavailable-flavoured failure on the next call.
type fakeS21 struct {
	mu           sync.Mutex
	accept       map[string]string
	profile      map[string]Profile
	transientErr error
}

func newFakeS21() *fakeS21 {
	return &fakeS21{accept: map[string]string{}, profile: map[string]Profile{}}
}

func (f *fakeS21) set(login, password string, p Profile) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.accept[login] = password
	if p.Login == "" {
		p.Login = login
	}
	f.profile[login] = p
}

func (f *fakeS21) failTransient(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.transientErr = err
}

func (f *fakeS21) Authenticate(_ context.Context, login, password string) (Profile, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.transientErr != nil {
		err := f.transientErr
		f.transientErr = nil
		return Profile{}, err
	}
	if want, ok := f.accept[login]; ok && want == password {
		return f.profile[login], nil
	}
	return Profile{}, ErrInvalidCredentials
}

// errPlaintextCipher is a Cipher that fails Decrypt — used to test the
// markBad-on-decrypt-failure path in PickHealthy.
type errPlaintextCipher struct{}

func (errPlaintextCipher) Encrypt(s string) (string, error) { return s, nil }
func (errPlaintextCipher) Decrypt(string) (string, error)   { return "", errors.New("decrypt failed") }
