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

	"github.com/zalando/go-keyring"
)

const (
	serviceName = "go-agents-go"
	accountKey  = "anthropic_api_key"
)

// Vault stores sensitive credentials in the OS native keyring (GNOME Keyring /
// KWallet / Windows Credential Manager), falling back to an AES-256-GCM
// encrypted 0600 file if no Secret Service daemon is available.
type Vault struct {
	fallbackPath string
	backend      string
}

func New() *Vault {
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		cfgDir = os.TempDir()
	}
	return &Vault{
		fallbackPath: filepath.Join(cfgDir, "go-agents-go", "secrets.enc"),
		backend:      "Cofre do SO (Keyring)",
	}
}

func (v *Vault) BackendName() string {
	return v.backend
}

// SetAPIKey saves the Anthropic API key securely (never in plain JSON).
func (v *Vault) SetAPIKey(key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return v.DeleteAPIKey()
	}
	if err := keyring.Set(serviceName, accountKey, key); err == nil {
		v.backend = "Cofre do SO (Keyring)"
		_ = os.Remove(v.fallbackPath)
		return nil
	}
	// Fallback to encrypted 0600 file when OS keyring daemon is unavailable.
	v.backend = "Arquivo criptografado (0600)"
	return v.writeFallback(map[string]string{accountKey: key})
}

// GetAPIKey retrieves the stored API key, or ("", nil) if not configured.
func (v *Vault) GetAPIKey() (string, error) {
	val, err := keyring.Get(serviceName, accountKey)
	if err == nil && val != "" {
		v.backend = "Cofre do SO (Keyring)"
		return val, nil
	}
	if err != nil && !errors.Is(err, keyring.ErrNotFound) {
		// Keyring might be unavailable; try encrypted fallback.
		m, ferr := v.readFallback()
		if ferr == nil {
			if k := m[accountKey]; k != "" {
				v.backend = "Arquivo criptografado (0600)"
				return k, nil
			}
		}
		return "", nil
	}
	// Also check fallback in case keyring was previously unavailable.
	if m, ferr := v.readFallback(); ferr == nil {
		if k := m[accountKey]; k != "" {
			v.backend = "Arquivo criptografado (0600)"
			return k, nil
		}
	}
	return "", nil
}

// DeleteAPIKey removes the stored API key from both keyring and fallback file.
func (v *Vault) DeleteAPIKey() error {
	_ = keyring.Delete(serviceName, accountKey)
	if err := os.Remove(v.fallbackPath); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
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
