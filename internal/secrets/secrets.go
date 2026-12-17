package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/zalando/go-keyring"
)

const (
	serviceName    = "go-agents-go"
	accountKey     = "anthropic_api_key"
	keyringTimeout = 1500 * time.Millisecond

	// Named vault keys for each supported agent provider's optional API key.
	AnthropicAPIKey = "anthropic_api_key"
	OpenAIAPIKey    = "openai_api_key"
	GeminiAPIKey    = "gemini_api_key"
)

// Vault stores sensitive credentials in the OS native keyring (GNOME Keyring /
// KWallet / Windows Credential Manager), falling back to an AES-256-GCM
// encrypted 0600 file if no Secret Service daemon is available or if it times out.
type Vault struct {
	mu           sync.RWMutex
	fallbackPath string
	backend      string
	cache        map[string]string
	cachedKeys   map[string]bool
}

var errKeyringTimeout = errors.New("os keyring timeout")

func keyringGetWithTimeout(service, user string) (string, error) {
	type res struct {
		val string
		err error
	}
	ch := make(chan res, 1)
	go func() {
		v, err := keyring.Get(service, user)
		ch <- res{val: v, err: err}
	}()
	select {
	case r := <-ch:
		return r.val, r.err
	case <-time.After(keyringTimeout):
		return "", errKeyringTimeout
	}
}

func keyringSetWithTimeout(service, user, pass string) error {
	ch := make(chan error, 1)
	go func() {
		ch <- keyring.Set(service, user, pass)
	}()
	select {
	case err := <-ch:
		return err
	case <-time.After(keyringTimeout):
		return errKeyringTimeout
	}
}

func keyringDeleteWithTimeout(service, user string) error {
	ch := make(chan error, 1)
	go func() {
		ch <- keyring.Delete(service, user)
	}()
	select {
	case err := <-ch:
		return err
	case <-time.After(keyringTimeout):
		return errKeyringTimeout
	}
}

func New() *Vault {
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		cfgDir = os.TempDir()
	}
	return &Vault{
		fallbackPath: filepath.Join(cfgDir, "go-agents-go", "secrets.enc"),
		backend:      "Cofre do SO (Keyring)",
		cache:        make(map[string]string),
		cachedKeys:   make(map[string]bool),
	}
}

func (v *Vault) ensureMapsLocked() {
	if v.cache == nil {
		v.cache = make(map[string]string)
	}
	if v.cachedKeys == nil {
		v.cachedKeys = make(map[string]bool)
	}
}

// SSHPasswordKey returns the vault key used for a remote SSH project's password or key passphrase.
func SSHPasswordKey(projectID string) string {
	return "ssh_secret_" + projectID
}

func (v *Vault) BackendName() string {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.backend
}

// SetSecret saves a named secret securely in the OS keyring or encrypted 0600 fallback file.
func (v *Vault) SetSecret(name, value string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("empty secret name")
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return v.DeleteSecret(name)
	}
	if err := keyringSetWithTimeout(serviceName, name, value); err == nil {
		v.mu.Lock()
		v.ensureMapsLocked()
		v.backend = "Cofre do SO (Keyring)"
		v.cache[name] = value
		v.cachedKeys[name] = true
		v.mu.Unlock()
		// Clean up this key from fallback file if it existed there previously.
		if m, ferr := v.readFallback(); ferr == nil {
			if _, ok := m[name]; ok {
				delete(m, name)
				if len(m) == 0 {
					_ = os.Remove(v.fallbackPath)
				} else {
					_ = v.writeFallback(m)
				}
			}
		}
		return nil
	}
	// Fallback to encrypted 0600 file when OS keyring daemon is unavailable or timed out.
	m, err := v.readFallback()
	if err != nil {
		m = make(map[string]string)
	}
	m[name] = value
	if err := v.writeFallback(m); err != nil {
		return err
	}
	v.mu.Lock()
	v.ensureMapsLocked()
	v.backend = "Arquivo criptografado (0600)"
	v.cache[name] = value
	v.cachedKeys[name] = true
	v.mu.Unlock()
	return nil
}

// GetSecret retrieves a named secret, or ("", nil) if not configured.
func (v *Vault) GetSecret(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", nil
	}
	v.mu.RLock()
	if v.cachedKeys != nil && v.cachedKeys[name] {
		val := v.cache[name]
		v.mu.RUnlock()
		return val, nil
	}
	v.mu.RUnlock()

	val, err := keyringGetWithTimeout(serviceName, name)
	if err == nil && val != "" {
		v.mu.Lock()
		v.ensureMapsLocked()
		v.backend = "Cofre do SO (Keyring)"
		v.cache[name] = val
		v.cachedKeys[name] = true
		v.mu.Unlock()
		return val, nil
	}
	if err != nil && !errors.Is(err, keyring.ErrNotFound) {
		// Keyring might be unavailable or timed out; try encrypted fallback.
		m, ferr := v.readFallback()
		if ferr == nil {
			if k := m[name]; k != "" {
				v.mu.Lock()
				v.ensureMapsLocked()
				v.backend = "Arquivo criptografado (0600)"
				v.cache[name] = k
				v.cachedKeys[name] = true
				v.mu.Unlock()
				return k, nil
			}
		}
		v.mu.Lock()
		v.ensureMapsLocked()
		v.backend = "Arquivo criptografado (0600)"
		v.cache[name] = ""
		v.cachedKeys[name] = true
		v.mu.Unlock()
		return "", nil
	}
	// Also check fallback in case keyring was previously unavailable.
	if m, ferr := v.readFallback(); ferr == nil {
		if k := m[name]; k != "" {
			v.mu.Lock()
			v.ensureMapsLocked()
			v.backend = "Arquivo criptografado (0600)"
			v.cache[name] = k
			v.cachedKeys[name] = true
			v.mu.Unlock()
			return k, nil
		}
	}
	v.mu.Lock()
	v.ensureMapsLocked()
	v.cache[name] = ""
	v.cachedKeys[name] = true
	v.mu.Unlock()
	return "", nil
}

// DeleteSecret removes a named secret from both keyring and fallback file.
func (v *Vault) DeleteSecret(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	_ = keyringDeleteWithTimeout(serviceName, name)
	v.mu.Lock()
	v.ensureMapsLocked()
	v.cache[name] = ""
	v.cachedKeys[name] = true
	v.mu.Unlock()
	if m, err := v.readFallback(); err == nil {
		if _, ok := m[name]; ok {
			delete(m, name)
			if len(m) == 0 {
				if remErr := os.Remove(v.fallbackPath); remErr != nil && !os.IsNotExist(remErr) {
					return remErr
				}
			} else {
				return v.writeFallback(m)
			}
		}
	}
	return nil
}

// SetAPIKey saves the Anthropic API key securely (never in plain JSON).
func (v *Vault) SetAPIKey(key string) error {
	return v.SetSecret(accountKey, key)
}

// GetAPIKey retrieves the stored API key, or ("", nil) if not configured.
func (v *Vault) GetAPIKey() (string, error) {
	return v.GetSecret(accountKey)
}

// DeleteAPIKey removes the stored API key from both keyring and fallback file.
func (v *Vault) DeleteAPIKey() error {
	return v.DeleteSecret(accountKey)
}

func (v *Vault) deriveKey() []byte {
	host, _ := os.Hostname()
	home, _ := os.UserHomeDir()
	h := sha256.Sum256([]byte("go-agents-go-vault-v1|" + host + "|" + home))
	return h[:]
}

func (v *Vault) writeFallback(data map[string]string) error {
	if err := os.MkdirAll(filepath.Dir(v.fallbackPath), 0o700); err != nil {
		return err
	}
	plain, err := json.Marshal(data)
	if err != nil {
		return err
	}
	block, err := aes.NewCipher(v.deriveKey())
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return err
	}
	ciphertext := gcm.Seal(nonce, nonce, plain, nil)

	tmp := v.fallbackPath + ".tmp"
	if err := os.WriteFile(tmp, ciphertext, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, v.fallbackPath)
}

func (v *Vault) readFallback() (map[string]string, error) {
	raw, err := os.ReadFile(v.fallbackPath)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(v.deriveKey())
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	ns := gcm.NonceSize()
	if len(raw) < ns {
		return nil, fmt.Errorf("corrupted vault file")
	}
	plain, err := gcm.Open(nil, raw[:ns], raw[ns:], nil)
	if err != nil {
		return nil, err
	}
	var out map[string]string
	if err := json.Unmarshal(plain, &out); err != nil {
		return nil, err
	}
	return out, nil
}
