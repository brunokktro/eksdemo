package kubevirt_windows

import (
	"encoding/xml"
	"strings"
	"testing"
	"time"

	"github.com/brunokktro/eksdemo/pkg/template"
	corev1 "k8s.io/api/core/v1"
	storagev1 "k8s.io/api/storage/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/kubernetes/fake"
	"sigs.k8s.io/yaml"
)

func options(t *testing.T, version string) *Options {
	t.Helper()
	o := NewApp().Options.(*Options)
	o.Version, o.AdminPassword, o.DryRun = version, "Demo-Pass-12345", true
	if err := o.PreInstall(); err != nil {
		t.Fatal(err)
	}

	return o
}

func render(t *testing.T, o *Options) map[string]map[string]any {
	t.Helper()
	rendered, err := (&template.TextTemplate{Template: manifestTemplate}).Render(o)
	if err != nil {
		t.Fatal(err)
	}

	docs := map[string]map[string]any{}
	for _, doc := range strings.Split(rendered, "\n---\n") {
		object := map[string]any{}
		if err := yaml.Unmarshal([]byte(doc), &object); err != nil {
			t.Fatalf("a document of the manifest is not YAML: %v\n%s", err, doc)
		}
		if len(object) > 0 {
			docs[object["kind"].(string)] = object
		}
	}

	return docs
}

func at(t *testing.T, object map[string]any, path ...string) any {
	t.Helper()
	value, found, err := unstructured.NestedFieldNoCopy(object, path...)
	if err != nil || !found {
		t.Fatalf("no %s in the %s: %v", strings.Join(path, "."), object["kind"], err)
	}

	return value
}

// What differs between the two releases is what the runs of 2026-12-26 found: the firmware of the image, and the
// network card that the release has a driver for.
func TestTheManifestOfEachRelease(t *testing.T) {
	cases := []struct {
		version, disk, nic, urlEnd string
		uefi, drivers              bool
		commands                   int
	}{
		{"2025", "70Gi", "virtio", "_en-us.vhdx", true, true, 3},
		{"2022", "45Gi", "e1000e", "_en-us.vhd", false, false, 2},
	}
	for _, c := range cases {
		docs := render(t, options(t, c.version))
		if len(docs) != 4 {
			t.Fatalf("%s: a Secret, a DataVolume, a VirtualMachine and a Service, got %d kinds", c.version, len(docs))
		}

		volume := docs["DataVolume"]
		if got := at(t, volume, "spec", "storage", "resources", "requests", "storage"); got != c.disk {
			t.Errorf("%s: a volume of %v, want %s", c.version, got, c.disk)
		}
		if url := at(t, volume, "spec", "source", "http", "url").(string); !strings.HasSuffix(url, c.urlEnd) || !strings.Contains(url, "microsoft.com/") {
			t.Errorf("%s: the image is %s", c.version, url)
		}
		// A file, or the importer cannot write (see the comment of the template).
		if at(t, volume, "spec", "storage", "volumeMode") != "Filesystem" {
			t.Errorf("%s: the DataVolume is a file on a file system", c.version)
		}
		// Not asked for at once: the volume has to be created in the zone of the node that KubeVirt picks for the
		// machine, and an immediate binding picks a zone before any node is known.
		if annotations, found, _ := unstructured.NestedMap(volume, "metadata", "annotations"); found && len(annotations) > 0 {
			t.Errorf("%s: the DataVolume has annotations, and one of them may ask for the volume at once: %v", c.version, annotations)
		}
		// The machine names the DataVolume, which is what makes KubeVirt its first consumer.
		volumes0 := at(t, docs["VirtualMachine"], "spec", "template", "spec", "volumes").([]any)[0].(map[string]any)
		if name, _, _ := unstructured.NestedString(volumes0, "dataVolume", "name"); name != "windows" {
			t.Errorf("%s: the system disk of the machine is not the DataVolume: %v", c.version, volumes0)
		}

		domain := at(t, docs["VirtualMachine"], "spec", "template", "spec", "domain").(map[string]any)
		_, uefi, _ := unstructured.NestedMap(domain, "firmware", "bootloader", "efi")
		if uefi != c.uefi {
			t.Errorf("%s: UEFI %v, want %v", c.version, uefi, c.uefi)
		}
		interfaces := at(t, domain, "devices", "interfaces").([]any)
		if got := interfaces[0].(map[string]any)["model"]; got != c.nic {
			t.Errorf("%s: network card %v, want %s", c.version, got, c.nic)
		}
		disks := at(t, domain, "devices", "disks").([]any)
		volumes := at(t, docs["VirtualMachine"], "spec", "template", "spec", "volumes").([]any)
		want := 2
		if c.drivers {
			want = 3
		}
		if len(disks) != want || len(volumes) != want {
			t.Errorf("%s: %d disks and %d volumes, want %d of each", c.version, len(disks), len(volumes), want)
		}
		// Windows has no driver for a virtio disk before it is installed: the system disk is SATA in both.
		if bus := disks[0].(map[string]any)["disk"].(map[string]any)["bus"]; bus != "sata" {
			t.Errorf("%s: the system disk is on %v", c.version, bus)
		}

		answers := at(t, docs["Secret"], "stringData", "Unattend.xml").(string)
		if got := strings.Count(answers, "<SynchronousCommand "); got != c.commands {
			t.Errorf("%s: %d commands at the first logon, want %d", c.version, got, c.commands)
		}
		if c.drivers != strings.Contains(answers, "pnputil /add-driver") {
			t.Errorf("%s: the driver is installed only where the release needs it", c.version)
		}
		// With the driver, it is the first command: the others do not need the network, the machine does.
		if c.drivers && !strings.Contains(strings.SplitN(answers, "<Order>2</Order>", 2)[0], "pnputil") {
			t.Errorf("%s: the driver is not the first command", c.version)
		}

		selector := at(t, docs["Service"], "spec", "selector", "app")
		label := at(t, docs["VirtualMachine"], "spec", "template", "metadata", "labels", "app")
		if selector != label {
			t.Errorf("%s: the Service selects %v and the machine has %v", c.version, selector, label)
		}
	}
}

// The answer file is XML that Windows parses: a password with a character of XML in it must not break the file,
// and must reach Windows as it was typed.
func TestTheAnswerFileIsXML(t *testing.T) {
	o := options(t, "2025")
	o.AdminPassword = `P<ss&"word'>1`

	type value struct {
		Value string `xml:"Value"`
	}
	var parsed struct {
		Settings []struct {
			Pass       string `xml:"pass,attr"`
			Components []struct {
				Accounts struct {
					Administrator value `xml:"AdministratorPassword"`
				} `xml:"UserAccounts"`
				AutoLogon struct {
					Password value `xml:"Password"`
				} `xml:"AutoLogon"`
				Commands []struct {
					Line string `xml:"CommandLine"`
				} `xml:"FirstLogonCommands>SynchronousCommand"`
			} `xml:"component"`
		} `xml:"settings"`
	}
	if err := xml.Unmarshal([]byte(o.Unattend()), &parsed); err != nil {
		t.Fatalf("the answer file is not XML: %v", err)
	}

	found := false
	for _, s := range parsed.Settings {
		for _, c := range s.Components {
			if c.Accounts.Administrator.Value == "" {
				continue
			}
			found = true
			if c.Accounts.Administrator.Value != o.AdminPassword || c.AutoLogon.Password.Value != o.AdminPassword {
				t.Errorf("the password reaches Windows changed: %q and %q", c.Accounts.Administrator.Value, c.AutoLogon.Password.Value)
			}
			if len(c.Commands) != 3 || !strings.Contains(c.Commands[1].Line, "<h1>Hello from a Windows virtual machine") {
				t.Errorf("the commands reach Windows changed: %+v", c.Commands)
			}
		}
	}
	if !found {
		t.Errorf("the answer file sets no password of the Administrator")
	}
}

func TestFlagsThatAreRefused(t *testing.T) {
	cases := []struct {
		name string
		set  func(*Options)
		want string
	}{
		{"a release that was not run", func(o *Options) { o.Version = "2019" }, "2025 or 2022"},
		{"a short password", func(o *Options) { o.AdminPassword = "Ab1!" }, "8 characters"},
		{"a password of one kind of character", func(o *Options) { o.AdminPassword = "onlylowercase" }, "three of these kinds"},
		{"a password of two kinds", func(o *Options) { o.AdminPassword = "lowerUPPER" }, "three of these kinds"},
		{"memory that is not a quantity", func(o *Options) { o.Memory = "four gigabytes" }, "--memory"},
		{"an image that is not https", func(o *Options) { o.ImageURL = "http://example.com/windows.vhd" }, "https"},
		{"a disk size that is not a quantity", func(o *Options) { o.DiskSize = "big" }, "--disk-size"},
	}
	for _, c := range cases {
		o := NewApp().Options.(*Options)
		o.Version, o.AdminPassword, o.DryRun = "2025", "Demo-Pass-12345", true
		c.set(o)
		if err := o.PreInstall(); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want an error with %q", c.name, err, c.want)
		}
	}

	// An image of the person keeps its address, and the size that goes with the release unless another is given.
	o := NewApp().Options.(*Options)
	o.Version, o.AdminPassword, o.DryRun, o.ImageURL = "2022", "Demo-Pass-12345", true, "https://example.com/pt-br.vhd"
	if err := o.PreInstall(); err != nil || o.ImageURL != "https://example.com/pt-br.vhd" || o.DiskSize != "45Gi" {
		t.Errorf("an image of the person: %v, %s, %s", err, o.ImageURL, o.DiskSize)
	}
}

func object(apiVersion, kind, namespace, objectName string) *unstructured.Unstructured {
	o := &unstructured.Unstructured{Object: map[string]any{"apiVersion": apiVersion, "kind": kind}}
	o.SetNamespace(namespace)
	o.SetName(objectName)

	return o
}

var listKinds = map[schema.GroupVersionResource]string{
	kubevirtsGVR: "KubeVirtList", cdisGVR: "CDIList", instancesGVR: "VirtualMachineInstanceList", volumesGVR: "DataVolumeList",
	{Version: "v1", Resource: "persistentvolumeclaims"}: "PersistentVolumeClaimList",
}

func TestItStopsWhenSomethingItStandsOnIsMissing(t *testing.T) {
	kubevirt := object("kubevirt.io/v1", "KubeVirt", "kubevirt", "kubevirt")
	importer := object("cdi.kubevirt.io/v1beta1", "CDI", "", "cdi")
	class := func(isDefault string) *storagev1.StorageClass {
		return &storagev1.StorageClass{ObjectMeta: metav1.ObjectMeta{Name: "gp3", Annotations: map[string]string{defaultClassAnnotation: isDefault}}}
	}

	cases := []struct {
		name    string
		dynamic []runtime.Object
		class   *storagev1.StorageClass
		want    string // "" when the install goes on
	}{
		{"all there", []runtime.Object{kubevirt, importer}, class("true"), ""},
		{"no KubeVirt", []runtime.Object{importer}, class("true"), "eksdemo install kubevirt -c demo"},
		{"no importer", []runtime.Object{kubevirt}, class("true"), "eksdemo install kubevirt-cdi -c demo"},
		{"a StorageClass that is not the default one", []runtime.Object{kubevirt, importer}, class("false"), "eksdemo install storage-ebs-csi -c demo"},
	}
	for _, c := range cases {
		dynamicClient := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), listKinds, c.dynamic...)
		err := requirements(fake.NewSimpleClientset(c.class), dynamicClient, "demo")
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: %v", c.name, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s: got %v, want an error with %q", c.name, err, c.want)
		}
	}
}

func TestTheUninstallWaitsForTheMachineAndItsVolume(t *testing.T) {
	instance := object("kubevirt.io/v1", "VirtualMachineInstance", "vms", name)
	volume := object("cdi.kubevirt.io/v1beta1", "DataVolume", "vms", name)
	claim := &corev1.PersistentVolumeClaim{TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "PersistentVolumeClaim"}, ObjectMeta: metav1.ObjectMeta{Namespace: "vms", Name: name}}
	other := object("kubevirt.io/v1", "VirtualMachineInstance", "vms", "cirros") // the Linux machine of the other example

	cases := []struct {
		name    string
		objects []runtime.Object
		want    string // what is left, "" when all is gone
	}{
		{"all gone", nil, ""},
		{"another machine in the namespace", []runtime.Object{other}, ""},
		{"the instance", []runtime.Object{instance, volume}, "the instance of the machine"},
		{"the DataVolume", []runtime.Object{volume}, "the DataVolume"},
		{"the claim", []runtime.Object{claim}, "the claim"},
	}
	for _, c := range cases {
		scheme := runtime.NewScheme()
		_ = corev1.AddToScheme(scheme)
		client := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(scheme, listKinds, c.objects...)
		left, err := leftOf(client, "vms")
		if err != nil || (c.want == "") != (left == "") || !strings.Contains(left, c.want) {
			t.Errorf("%s: left %q, %v, want %q", c.name, left, err, c.want)
		}
	}

	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	client := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(scheme, listKinds, claim)
	err := waitFor(client, "vms", 20*time.Millisecond, time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "the claim of its disk is still there") || !strings.Contains(err.Error(), "kubectl -n vms get") {
		t.Errorf("a volume that stays is an error that says what stays: %v", err)
	}
}
