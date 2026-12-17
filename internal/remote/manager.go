package remote

import (
	"context"
	"sync"

	"go-agents-go/internal/secrets"
	"go-agents-go/internal/store"
)

// Manager maintains active SSH/SFTP Client instances keyed by project ID.
type Manager struct {
	mu      sync.Mutex
	vault   *secrets.Vault
	clients map[string]*Client
}

func NewManager(vault *secrets.Vault) *Manager {
	return &Manager{
		vault:   vault,
		clients: make(map[string]*Client),
	}
}

// Get returns a Client for proj (creating one if needed, or recreating if config changed).
func (m *Manager) Get(proj *store.Project) *Client {
	if proj == nil || !proj.IsRemote() {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	if cli, ok := m.clients[proj.ID]; ok {
		if sameSSHConfig(cli.Config(), *proj.SSH) {
			return cli
		}
		cli.Close()
		delete(m.clients, proj.ID)
	}

	var sec string
	if m.vault != nil {
		sec, _ = m.vault.GetSecret(secrets.SSHPasswordKey(proj.ID))
	}
	cli := NewClient(*proj.SSH, sec)
	m.clients[proj.ID] = cli
	return cli
}

// Invalidate closes and removes any cached client for projID (e.g. after editing SSH settings or password).
func (m *Manager) Invalidate(projID string) {
	m.mu.Lock()
	cli, ok := m.clients[projID]
	if ok {
		delete(m.clients, projID)
	}
	m.mu.Unlock()
	if ok && cli != nil {
		cli.Close()
	}
}

// Status returns a short human-readable status ("connected", "error", "disconnected") and last error.
func (m *Manager) Status(projID string) (string, string) {
	m.mu.Lock()
	cli := m.clients[projID]
	m.mu.Unlock()
	if cli == nil {
		return "disconnected", ""
	}
	if cli.Connected() {
		return "connected", ""
	}
	if errMsg := cli.LastError(); errMsg != "" {
		return "error", errMsg
	}
	return "disconnected", ""
}

// TestConfig tests a candidate SSHConfig + secret without storing it in the pool.
func (m *Manager) TestConfig(ctx context.Context, cfg store.SSHConfig, secret string) (string, error) {
	cli := NewClient(cfg, secret)
	defer cli.Close()
	return cli.TestConnection(ctx)
}

// CloseAll disconnects all active SSH/SFTP clients (called on app exit).
func (m *Manager) CloseAll() {
	m.mu.Lock()
	all := make([]*Client, 0, len(m.clients))
	for id, cli := range m.clients {
		all = append(all, cli)
		delete(m.clients, id)
	}
	m.mu.Unlock()
	for _, cli := range all {
		cli.Close()
	}
}

func sameSSHConfig(a, b store.SSHConfig) bool {
	if a.Host != b.Host || a.Port != b.Port || a.User != b.User ||
		a.KeyPath != b.KeyPath || a.BasePath != b.BasePath ||
		a.AllowExec != b.AllowExec || a.RequireExecApproval != b.RequireExecApproval {
		return false
	}
	if len(a.WritePaths) != len(b.WritePaths) {
		return false
	}
	for i := range a.WritePaths {
		if a.WritePaths[i] != b.WritePaths[i] {
			return false
		}
	}
	return true
}
