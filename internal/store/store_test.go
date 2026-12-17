package store

import (
	"path/filepath"
	"testing"
)

func TestGroupsProjectsChatsCRUD(t *testing.T) {
	dir := t.TempDir()
	stateFile := filepath.Join(dir, "state.json")

	st, err := OpenAt(stateFile, dir)
	if err != nil {
		t.Fatalf("OpenAt: %v", err)
	}

	g := st.AddGroup("Cliente X")
	p := st.AddProject(filepath.Join(dir, "proj-a"), g.ID)
	if p.GroupID != g.ID {
		t.Fatalf("expected group %q, got %q", g.ID, p.GroupID)
	}

	c2 := st.NewChat(p.ID, "Bug fix")
	st.RenameChat(p.ID, c2.ID, "Bug fix auth")
	if got := st.FindChat(p.ID, c2.ID).Title; got != "Bug fix auth" {
		t.Fatalf("got title %q", got)
	}

	// Deleting a group must move its projects to "" (Sem grupo), never delete them.
	st.DeleteGroup(g.ID)
	if got := st.FindProject(p.ID); got == nil || got.GroupID != "" {
		t.Fatalf("expected project moved to ungrouped, got %+v", got)
	}

	if err := st.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	st2, err := OpenAt(stateFile, "")
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if len(st2.Data.Projects) != 2 {
		t.Fatalf("expected 2 persisted projects, got %d", len(st2.Data.Projects))
	}
}

func TestSSHProjectPersistence(t *testing.T) {
	dir := t.TempDir()
	stateFile := filepath.Join(dir, "state.json")

	st, err := OpenAt(stateFile, "")
	if err != nil {
		t.Fatalf("OpenAt: %v", err)
	}
	g := st.AddGroup("Cliente VPN")
	p := st.AddSSHProject("WP Staging", g.ID, SSHConfig{
		Host:                "dev-staging",
		Port:                2222,
		User:                "deploy",
		BasePath:            "/var/www/site",
		WritePaths:          []string{"wp-content/plugins/meu-plugin", "  "},
		AllowExec:           true,
		RequireExecApproval: true,
	})
	if !p.IsRemote() {
		t.Fatalf("expected IsRemote() == true")
	}
	if len(p.SSH.WritePaths) != 1 || p.SSH.WritePaths[0] != "wp-content/plugins/meu-plugin" {
		t.Fatalf("unexpected write paths: %#v", p.SSH.WritePaths)
	}
	if err := st.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	st2, err := OpenAt(stateFile, "")
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	got := st2.FindProject(p.ID)
	if got == nil || !got.IsRemote() {
		t.Fatalf("reopened project missing or not remote: %+v", got)
	}
	if got.SSH.Host != "dev-staging" || got.SSH.Port != 2222 || got.SSH.BasePath != "/var/www/site" {
		t.Fatalf("unexpected SSH config after reload: %+v", got.SSH)
	}
}
