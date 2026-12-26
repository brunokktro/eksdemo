package cluster

import (
	"reflect"
	"strings"
	"testing"
	"time"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
)

func pv(name, driver, handle string, policy corev1.PersistentVolumeReclaimPolicy, claim string) *corev1.PersistentVolume {
	out := &corev1.PersistentVolume{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Spec:       corev1.PersistentVolumeSpec{PersistentVolumeReclaimPolicy: policy},
	}
	if driver != "" {
		out.Spec.CSI = &corev1.CSIPersistentVolumeSource{Driver: driver, VolumeHandle: handle}
	}
	if claim != "" {
		ns, n, _ := strings.Cut(claim, "/")
		out.Spec.ClaimRef = &corev1.ObjectReference{Namespace: ns, Name: n}
	}

	return out
}

func TestVolumesOfClaims(t *testing.T) {
	del, retain := corev1.PersistentVolumeReclaimDelete, corev1.PersistentVolumeReclaimRetain
	objects := []runtime.Object{
		pv("b", "ebs.csi.aws.com", "vol-0bbb", del, "kubecost/data"),
		pv("a", "ebs.csi.eks.amazonaws.com", "vol-0aaa", del, "shop/orders"),   // EKS Auto Mode
		pv("released", "ebs.csi.aws.com", "vol-0ccc", del, ""),                 // its claim is gone already
		pv("kept", "ebs.csi.aws.com", "vol-0ddd", retain, "shop/keep"),         // whoever set Retain wants it to stay
		pv("efs", "efs.csi.aws.com", "fs-0123::fsap-0123", del, "shop/shared"), // not an EBS volume
		pv("other", "ebs.csi.aws.com", "something-else", del, "shop/odd"),      // not an EBS volume id
		pv("ceph", "rbd.csi.ceph.com", "vol-0eee", del, "shop/ceph"),           // an id that looks like one, of another driver
		pv("in-tree", "", "", del, "shop/old"),                                 // no CSI source
	}

	got, err := volumesOfClaims(fake.NewSimpleClientset(objects...))
	if err != nil {
		t.Fatal(err)
	}
	want := []clusterVolume{{"vol-0aaa", "shop/orders"}, {"vol-0bbb", "kubecost/data"}, {"vol-0ccc", "no claim"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
}

// fakeVolumes answers DescribeVolumes with the states of each volume in turn, the last one for good.
type fakeVolumes struct {
	states  map[string][]types.VolumeState
	deleted []string
}

func (f *fakeVolumes) DescribeVolumes(id string) ([]types.Volume, error) {
	states, ok := f.states[id]
	if !ok || len(states) == 0 {
		return nil, nil // the volume is not in the account
	}
	if len(states) > 1 {
		f.states[id] = states[1:]
	}

	return []types.Volume{{VolumeId: awssdk.String(id), State: states[0], Size: awssdk.Int32(32)}}, nil
}

func (f *fakeVolumes) DeleteVolume(id string) error {
	f.deleted = append(f.deleted, id)
	return nil
}

func TestDeleteVolumes(t *testing.T) {
	volumes := []clusterVolume{{"vol-0aaa", "shop/orders"}, {"vol-0bbb", "kubecost/data"}, {"vol-0ccc", "no claim"}, {"vol-0ddd", "shop/gone"}}
	api := &fakeVolumes{states: map[string][]types.VolumeState{
		"vol-0aaa": {types.VolumeStateAvailable},                         // left by the cluster
		"vol-0bbb": {types.VolumeStateInUse, types.VolumeStateAvailable}, // its node is being terminated
		"vol-0ccc": {types.VolumeStateDeleting},                          // the driver got to it
		// vol-0ddd is not in the account: deleted already
	}}

	deleted, err := deleteVolumes(api, volumes, time.Second, time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"vol-0aaa", "vol-0bbb"}; !reflect.DeepEqual(api.deleted, want) {
		t.Errorf("deleted %v, want %v", api.deleted, want)
	}
	if len(deleted) != 2 || !strings.Contains(deleted[0], "vol-0aaa (32 GiB) of the claim shop/orders") {
		t.Errorf("the lines say what was deleted: %v", deleted)
	}
}

func TestDeleteVolumesSaysWhatIsStillAttached(t *testing.T) {
	api := &fakeVolumes{states: map[string][]types.VolumeState{
		"vol-0aaa": {types.VolumeStateInUse},
		"vol-0bbb": {types.VolumeStateAvailable},
	}}

	deleted, err := deleteVolumes(api, []clusterVolume{{"vol-0aaa", "shop/orders"}, {"vol-0bbb", "kubecost/data"}}, 20*time.Millisecond, time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "vol-0aaa of the claim shop/orders (in-use)") || !strings.Contains(err.Error(), "eksdemo delete volume") {
		t.Errorf("a volume that stays attached is an error with its id and what to do: %v", err)
	}
	// The one that could be deleted was, even with the other one stuck.
	if len(deleted) != 1 || !reflect.DeepEqual(api.deleted, []string{"vol-0bbb"}) {
		t.Errorf("deleted %v (%v)", api.deleted, deleted)
	}
}

func TestDeleteVolumesWithNothingToDo(t *testing.T) {
	api := &fakeVolumes{}
	if deleted, err := deleteVolumes(api, nil, time.Second, time.Millisecond); err != nil || len(deleted) != 0 || len(api.deleted) != 0 {
		t.Errorf("no volume, nothing done: %v %v", deleted, err)
	}
}
