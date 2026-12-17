//go:build windows

package remote

import "golang.org/x/crypto/ssh"

// sshAgentAuth on Windows gracefully skips Unix-socket ssh-agent so key files
// (~/.ssh/id_ed25519, ~/.ssh/id_rsa) and vault passwords are used seamlessly.
func sshAgentAuth() (ssh.AuthMethod, func(), bool) {
	return nil, nil, false
}
