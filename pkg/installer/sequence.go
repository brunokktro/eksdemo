package installer

import (
	"errors"

	"github.com/brunokktro/eksdemo/pkg/application"
)

// Sequence is one application made of several installers: charts that are released together and only work
// together, such as the four of Istio ambient mode. Install runs them in order and stops at the first error.
// Uninstall runs them in reverse order and does not stop: an install that failed half way leaves only some of
// the releases, and the uninstall has to remove the ones that are there. The errors are returned together.
type Sequence struct {
	Installers []application.Installer

	// Strict makes the uninstall stop at the first error. It is for a sequence where a later removal is only safe
	// once an earlier one has ended, such as an operator that has to outlive the objects it manages.
	Strict bool
}

func (s *Sequence) Install(options application.Options) error {
	for _, i := range s.Installers {
		if err := i.Install(options); err != nil {
			return err
		}
	}
	return nil
}

func (s *Sequence) Uninstall(options application.Options) error {
	var errs []error
	for n := len(s.Installers) - 1; n >= 0; n-- {
		if err := s.Installers[n].Uninstall(options); err != nil {
			if s.Strict {
				return err
			}
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (s *Sequence) SetDryRun() {
	for _, i := range s.Installers {
		i.SetDryRun()
	}
}

// Type is the type of the first installer: it decides which flags the install command gets.
func (s *Sequence) Type() application.InstallerType {
	return s.Installers[0].Type()
}
