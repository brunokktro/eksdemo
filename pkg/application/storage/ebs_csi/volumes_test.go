package ebs_csi

import (
	"context"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func pv(name, driver, handle string, phase corev1.PersistentVolumePhase, claim string) *corev1.PersistentVolume {
	v := &corev1.PersistentVolume{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Spec: corev1.PersistentVolumeSpec{
			PersistentVolumeReclaimPolicy: corev1.PersistentVolumeReclaimDelete,
			PersistentVolumeSource: corev1.PersistentVolumeSource{
				CSI: &corev1.CSIPersistentVolumeSource{Driver: driver, VolumeHandle: handle},
			},
		},
		Status: corev1.PersistentVolumeStatus{Phase: phase},
	}
	if claim != "" {
		v.Spec.ClaimRef = &corev1.ObjectReference{Namespace: "kubecost", Name: claim}
	}
	return v
}

func claim(name string, inDeletion bool) *corev1.PersistentVolumeClaim {
	c := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "kubecost"}}
	if inDeletion {
		now := metav1.NewTime(time.Now())
		c.DeletionTimestamp = &now
		c.Finalizers = []string{"kubernetes.io/pvc-protection"}
	}
	return c
}

// The four states of a volume right after the uninstall of an application that deleted its claims, as on the
// cluster of 2026-12-25, and the volumes that are not the business of this uninstall.
func TestVolumesOfDriver(t *testing.T) {
	kept := pv("pv-kept", driverName, "vol-0kept", corev1.VolumeReleased, "")
	kept.Spec.PersistentVolumeReclaimPolicy = corev1.PersistentVolumeReclaimRetain

	client := fake.NewSimpleClientset(
		pv("pv-released", driverName, "vol-0released", corev1.VolumeReleased, "gone-claim"),
		pv("pv-claim-gone", driverName, "vol-0claimgone", corev1.VolumeBound, "gone-claim"),
		pv("pv-claim-leaving", driverName, "vol-0leaving", corev1.VolumeBound, "leaving"),
		pv("pv-in-use", driverName, "vol-0inuse", corev1.VolumeBound, "in-use"),
		kept,
		pv("pv-of-efs", "efs.csi.aws.com", "fs-0123", corev1.VolumeReleased, "gone-claim"),
		claim("leaving", true),
		claim("in-use", false),
	)

	leaving, staying, err := volumesOfDriver(client)
	if err != nil {
		t.Fatal(err)
	}
	wantLeaving := "pv-claim-gone (vol-0claimgone), pv-claim-leaving (vol-0leaving), pv-released (vol-0released)"
	if got := strings.Join(leaving, ", "); got != wantLeaving {
		t.Errorf("on their way out:\n got %s\nwant %s", got, wantLeaving)
	}
	wantStaying := "pv-in-use (vol-0inuse), pv-kept (vol-0kept)"
	if got := strings.Join(staying, ", "); got != wantStaying {
		t.Errorf("staying:\n got %s\nwant %s", got, wantStaying)
	}
}

// The wait ends when the driver has deleted what was on its way out, and a volume in use does not hold it.
func TestWaitForDeletions(t *testing.T) {
	client := fake.NewSimpleClientset(
		pv("pv-released", driverName, "vol-0released", corev1.VolumeReleased, "gone-claim"),
		pv("pv-in-use", driverName, "vol-0inuse", corev1.VolumeBound, "in-use"),
		claim("in-use", false),
	)

	// The driver, deleting the volume a moment later.
	go func() {
		time.Sleep(30 * time.Millisecond)
		_ = client.CoreV1().PersistentVolumes().Delete(context.Background(), "pv-released", metav1.DeleteOptions{})
	}()

	start := time.Now()
	if err := waitForDeletions(client, 2*time.Second, 5*time.Millisecond); err != nil {
		t.Fatalf("the volume was deleted in time: %v", err)
	}
	if time.Since(start) < 25*time.Millisecond {
		t.Error("the wait ended before the volume was deleted")
	}
	if _, err := client.CoreV1().PersistentVolumes().Get(context.Background(), "pv-in-use", metav1.GetOptions{}); err != nil {
		t.Errorf("the volume in use was touched: %v", err)
	}

	// Nothing of the driver in the cluster: no wait and no error.
	if err := waitForDeletions(fake.NewSimpleClientset(), time.Second, 5*time.Millisecond); err != nil {
		t.Errorf("empty cluster: %v", err)
	}
}

// A volume that the driver does not delete in time stops the uninstall, and the error names the EBS volume: with
// the driver gone nothing would delete it.
func TestWaitForDeletionsStopsTheUninstall(t *testing.T) {
	client := fake.NewSimpleClientset(pv("pv-stuck", driverName, "vol-0stuck", corev1.VolumeReleased, "gone-claim"))

	err := waitForDeletions(client, 30*time.Millisecond, 5*time.Millisecond)
	if err == nil {
		t.Fatal("a volume that is not deleted in time must stop the uninstall of the driver")
	}
	for _, want := range []string{"pv-stuck", "vol-0stuck", "The driver is kept"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error does not say %q: %v", want, err)
		}
	}
}
