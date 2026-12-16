package installer

import "github.com/brunokktro/eksdemo/pkg/application"

// WithCleanup wraps an installer and runs After once its uninstall has ended without error. It is for what the
// uninstall of a chart leaves in the cluster: objects created by Helm hooks, by the application at run time, or by
// the post-install resources of eksdemo.
type WithCleanup struct {
	application.Installer

	After func(options application.Options) error
}

func (i *WithCleanup) Uninstall(options application.Options) error {
	if err := i.Installer.Uninstall(options); err != nil {
		return err
	}
	return i.After(options)
}
