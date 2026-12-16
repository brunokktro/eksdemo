package installer

import (
	"errors"
	"testing"

	"github.com/brunokktro/eksdemo/pkg/application"
)

type fakeInstaller struct {
	application.Installer
	err   error
	calls *[]string
}

func (f *fakeInstaller) Uninstall(application.Options) error {
	*f.calls = append(*f.calls, "uninstall")
	return f.err
}

func TestWithCleanupRunsAfterTheUninstall(t *testing.T) {
	var calls []string
	i := &WithCleanup{
		Installer: &fakeInstaller{calls: &calls},
		After:     func(application.Options) error { calls = append(calls, "after"); return nil },
	}
	if err := i.Uninstall(nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(calls) != 2 || calls[0] != "uninstall" || calls[1] != "after" {
		t.Errorf("calls = %v, want uninstall then after", calls)
	}
}

// When the chart could not be uninstalled, what it created is still in use: nothing is cleaned.
func TestWithCleanupStopsWhenTheUninstallFails(t *testing.T) {
	var calls []string
	i := &WithCleanup{
		Installer: &fakeInstaller{calls: &calls, err: errors.New("release is locked")},
		After:     func(application.Options) error { calls = append(calls, "after"); return nil },
	}
	if err := i.Uninstall(nil); err == nil {
		t.Fatal("no error, want the one of the uninstall")
	}
	if len(calls) != 1 {
		t.Errorf("calls = %v, want only the uninstall", calls)
	}
}
