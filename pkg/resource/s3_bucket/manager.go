package s3_bucket

import (
	"errors"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/brunokktro/eksdemo/pkg/aws"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/spf13/cobra"
)

type Manager struct {
	DryRun   bool
	s3Client *aws.S3Client
	s3Getter *Getter
}

func (m *Manager) Init() {
	if m.s3Client == nil {
		m.s3Client = aws.NewS3Client()
	}
	m.s3Getter = NewGetter(m.s3Client)
}

func (m *Manager) Create(options resource.Options) error {
	bucketOptions, ok := options.(*BucketOptions)
	if !ok {
		return fmt.Errorf("internal error, unable to cast options to BucketOptions")
	}

	_, err := m.s3Getter.GetBucketByName(bucketOptions.BucketName)

	if err == nil {
		fmt.Printf("Bucket %q already exists\n", bucketOptions.BucketName)
		return nil
	} else {
		if _, ok := err.(resource.NotFoundError); !ok {
			// Return an error if it's anything other than resource not found
			return err
		}
	}

	if m.DryRun {
		return m.dryRun(bucketOptions)
	}

	fmt.Printf("Creating Bucket: %s...", bucketOptions.BucketName)

	err = m.s3Client.CreateBucket(bucketOptions.BucketName, options.Common().Region)
	if err != nil {
		return err
	}
	fmt.Println("done")

	return nil
}

func (m *Manager) Delete(options resource.Options) error {
	bucketOptions, ok := options.(*BucketOptions)
	if !ok {
		return fmt.Errorf("internal error, unable to cast options to BucketOptions")
	}

	return deleteIfEmpty(m.s3Client, bucketOptions.BucketName)
}

type bucketClient interface {
	IsBucketEmpty(name string) (bool, error)
	DeleteBucket(name string) error
}

// deleteIfEmpty deletes the bucket only when it has no object. What an application wrote in its bucket, such as
// backups, is data of the user: it is kept, and the command that deletes it is printed.
func deleteIfEmpty(client bucketClient, name string) error {
	empty, err := client.IsBucketEmpty(name)
	if err != nil {
		var notFound *types.NoSuchBucket
		if errors.As(err, &notFound) {
			fmt.Printf("Bucket %q does not exist\n", name)
			return nil
		}
		return fmt.Errorf("failed to list the objects of bucket %q: %w", name, err)
	}

	if !empty {
		fmt.Printf("Bucket %q is not empty and was kept. To delete it with everything in it:\n  aws s3 rb s3://%s --force\n", name, name)
		return nil
	}

	fmt.Printf("Deleting empty bucket %q\n", name)
	if err := client.DeleteBucket(name); err != nil {
		return fmt.Errorf("failed to delete bucket %q: %w", name, err)
	}

	return nil
}

func (m *Manager) SetDryRun() {
	m.DryRun = true
}

func (m *Manager) Update(options resource.Options, cmd *cobra.Command) error {
	return fmt.Errorf("feature not supported")
}

func (m *Manager) dryRun(options *BucketOptions) error {
	fmt.Printf("\nS3 Bucket Manager Dry Run:\n")
	fmt.Printf("S3 API Call %q with request parameters:\n", "CreateBucket")
	fmt.Printf("Bucket: %q\n", options.BucketName)
	fmt.Printf("CreateBucketConfiguration.LocationConstraint: %q\n", options.Region)
	return nil
}
