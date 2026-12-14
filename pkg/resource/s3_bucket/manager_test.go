package s3_bucket

import (
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

type fakeBucket struct {
	empty   bool
	listErr error
	deleted []string
}

func (f *fakeBucket) IsBucketEmpty(string) (bool, error) { return f.empty, f.listErr }
func (f *fakeBucket) DeleteBucket(name string) error     { f.deleted = append(f.deleted, name); return nil }

// The bucket of an application is deleted with the application only when nothing is in it. A bucket with
// objects, such as the backups of Velero, is data of the user and stays.
func TestDeleteIfEmpty(t *testing.T) {
	for _, tt := range []struct {
		name    string
		bucket  *fakeBucket
		deletes int
		wantErr bool
	}{
		{"empty bucket", &fakeBucket{empty: true}, 1, false},
		{"bucket with objects", &fakeBucket{empty: false}, 0, false},
		{"bucket that is already gone", &fakeBucket{listErr: &types.NoSuchBucket{}}, 0, false},
		{"list fails", &fakeBucket{listErr: errors.New("access denied")}, 0, true},
	} {
		err := deleteIfEmpty(tt.bucket, "demo")
		if (err != nil) != tt.wantErr || len(tt.bucket.deleted) != tt.deletes {
			t.Errorf("%s: error = %v, deletes = %d, want error %v and %d delete(s)", tt.name, err, len(tt.bucket.deleted), tt.wantErr, tt.deletes)
		}
	}
}
