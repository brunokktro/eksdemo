package installer

import (
	"fmt"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/highlight"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	"github.com/brunokktro/eksdemo/pkg/kustomize"
	"github.com/brunokktro/eksdemo/pkg/template"
)

type KustomizeInstaller struct {
	ResourceTemplate  template.Template
	KustomizeTemplate template.Template
	DryRun            bool
}

func (i *KustomizeInstaller) Install(options application.Options) error {
	resources, err := i.ResourceTemplate.Render(options)
	if err != nil {
		return err
	}

	kustomization, err := i.KustomizeTemplate.Render(options)
	if err != nil {
		return err
	}

	yaml, err := kustomize.Kustomize(resources, kustomization)
	if err != nil {
		return err
	}

	if i.DryRun {
		fmt.Println("\nKustomize Installer Dry Run:")
		fmt.Println(highlight.YAML(yaml))
		return nil
	}

	err = kubernetes.CreateResources(options.KubeContext(), yaml)
	if err != nil {
		return err
	}

	return nil
}

func (i *KustomizeInstaller) SetDryRun() {
	i.DryRun = true
}

func (i *KustomizeInstaller) Type() application.InstallerType {
	return application.ManifestInstaller
}

func (i *KustomizeInstaller) Uninstall(options application.Options) error {
	resources, err := i.ResourceTemplate.Render(options)
	if err != nil {
		return err
	}

	kustomization, err := i.KustomizeTemplate.Render(options)
	if err != nil {
		return err
	}

	yaml, err := kustomize.Kustomize(resources, kustomization)
	if err != nil {
		return err
	}

	err = kubernetes.DeleteResources(options.KubeContext(), yaml)
	if err != nil {
		return err
	}

	return nil
}
