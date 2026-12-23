package ebs_csi

import (
	"testing"

	storagev1 "k8s.io/api/storage/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func class(name string, annotations map[string]string) storagev1.StorageClass {
	return storagev1.StorageClass{ObjectMeta: metav1.ObjectMeta{Name: name, Annotations: annotations}}
}

// The defect: "eksdemo install storage-ebs-csi" on a cluster that already had it took the default from its own
// class "gp3" and then stopped at Helm, and the next volume claim without a class stayed Pending.
func TestOtherDefaultClassesKeepsTheClassOfThisRelease(t *testing.T) {
	classes := []storagev1.StorageClass{
		class("gp2", map[string]string{IsDefaultStorageClassAnnotation: "true"}),
		class("gp3", map[string]string{IsDefaultStorageClassAnnotation: "true", helmReleaseAnnotation: releaseName}),
		class("gp3-encrypted", map[string]string{helmReleaseAnnotation: releaseName}),
		class("of-another-chart", map[string]string{IsDefaultStorageClassAnnotation: "true", helmReleaseAnnotation: "other"}),
		class("not-default", map[string]string{IsDefaultStorageClassAnnotation: "false"}),
		class("no-annotations", nil),
	}

	got := []string{}
	for _, sc := range otherDefaultClasses(classes, releaseName) {
		got = append(got, sc.Name)
	}
	if len(got) != 2 || got[0] != "gp2" || got[1] != "of-another-chart" {
		t.Errorf("classes to mark as non-default: %v, want gp2 and of-another-chart", got)
	}
}
