package aws

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

type S3Client struct {
	*s3.Client
}

func NewS3Client() *S3Client {
	return &S3Client{s3.NewFromConfig(GetConfig())}
}

func (c *S3Client) CreateBucket(name, region string) error {
	_, err := c.Client.CreateBucket(context.Background(), &s3.CreateBucketInput{
		Bucket: aws.String(name),
		CreateBucketConfiguration: &types.CreateBucketConfiguration{
			LocationConstraint: types.BucketLocationConstraint(region),
		},
	})

	return err
}

func (c *S3Client) GetBucketLocation(name string) (types.BucketLocationConstraint, error) {
	result, err := c.Client.GetBucketLocation(context.Background(), &s3.GetBucketLocationInput{
		Bucket: aws.String(name),
	})

	if err != nil {
		return types.BucketLocationConstraint(""), err
	}

	return result.LocationConstraint, nil
}

func (c *S3Client) ListBuckets() ([]types.Bucket, error) {
	result, err := c.Client.ListBuckets(context.Background(), &s3.ListBucketsInput{})

	if err != nil {
		return nil, err
	}

	return result.Buckets, nil
}

// Deletes the S3 bucket. All objects in the bucket must be deleted before the bucket itself can be deleted.
func (c *S3Client) DeleteBucket(name string) error {
	_, err := c.Client.DeleteBucket(context.Background(), &s3.DeleteBucketInput{
		Bucket: aws.String(name),
	})

	return err
}

// Reports whether the bucket has no object.
func (c *S3Client) IsBucketEmpty(name string) (bool, error) {
	result, err := c.Client.ListObjectsV2(context.Background(), &s3.ListObjectsV2Input{
		Bucket:  aws.String(name),
		MaxKeys: aws.Int32(1),
	})
	if err != nil {
		return false, err
	}

	return len(result.Contents) == 0, nil
}
