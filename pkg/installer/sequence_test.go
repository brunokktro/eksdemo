package installer

import (
	"errors"
	"reflect"
	"testing"

	"github.com/brunokktro/eksdemo/pkg/application"
)

type stepInstaller struct {
	name   string
	fail   bool
	dryRun bool
	log    *[]string
}

func (f *stepInstaller) Install(application.Options) error {
	*f.log = append(*f.log, "install "+f.name)
	if f.fail {
		return errors.New(f.name + " failed")
	}
	return nil
}

func (f *stepInstaller) Uninstall(application.Options) error {
	*f.log = append(*f.log, "uninstall "+f.name)
	if f.fail {
		return errors.New(f.name + " failed")
	}
	return nil
}

func (f *stepInstaller) SetDryRun()                      { f.dryRun = true }
func (f *stepInstaller) Type() application.InstallerType { return application.HelmInstaller }
func sequenceOf(log *[]string, failing string) (*Sequence, []*stepInstaller) {
	var fakes []*stepInstaller
	seq := &Sequence{}
	for _, name := range []string{"a", "b", "c"} {
		f := &stepInstaller{name: name, fail: name == failing, log: log}
		fakes = append(fakes, f)
		seq.Installers = append(seq.Installers, f)
	}
	return seq, fakes
}

func TestSequenceInstallsInOrderAndStopsAtTheFirstError(t *testing.T) {
	var log []string
	seq, _ := sequenceOf(&log, "")
	if err := seq.Install(nil); err != nil {
		t.Fatalf("install: %v", err)
	}
	if want := []string{"install a", "install b", "install c"}; !reflect.DeepEqual(log, want) {
		t.Fatalf("order: got %v, want %v", log, want)
	}

	log = nil
	seq, _ = sequenceOf(&log, "b")
	if err := seq.Install(nil); err == nil {
		t.Fatal("install: want the error of b")
	}
	if want := []string{"install a", "install b"}; !reflect.DeepEqual(log, want) {
		t.Fatalf("after an error: got %v, want %v", log, want)
	}
}

func TestSequenceUninstallsInReverseAndDoesNotStop(t *testing.T) {
	var log []string
	seq, _ := sequenceOf(&log, "b")
	err := seq.Uninstall(nil)
	if err == nil || err.Error() != "b failed" {
		t.Fatalf("uninstall: got %v, want the error of b", err)
	}
	if want := []string{"uninstall c", "uninstall b", "uninstall a"}; !reflect.DeepEqual(log, want) {
		t.Fatalf("order: got %v, want %v", log, want)
	}
}

func TestStrictSequenceStopsTheUninstallAtAnError(t *testing.T) {
	var log []string
	seq, _ := sequenceOf(&log, "b")
	seq.Strict = true
	if err := seq.Uninstall(nil); err == nil || err.Error() != "b failed" {
		t.Fatalf("uninstall: got %v, want the error of b", err)
	}
	if want := []string{"uninstall c", "uninstall b"}; !reflect.DeepEqual(log, want) {
		t.Fatalf("a strict sequence went on after the error: got %v, want %v", log, want)
	}
}

func TestSequenceSetsDryRunOnEveryInstaller(t *testing.T) {
	var log []string
	seq, fakes := sequenceOf(&log, "")
	seq.SetDryRun()
	for _, f := range fakes {
		if !f.dryRun {
			t.Fatalf("installer %s is not in dry run", f.name)
		}
	}
}
