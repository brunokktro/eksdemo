# The module of `eksdemo install example-opentofu`: one S3 bucket.
# The file ends in .tofu, which only OpenTofu reads: Terraform would find an empty module here.

terraform {
  required_version = ">= 1.8.0"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = ">= 5.0"
    }
  }
}

variable "bucket_name" {
  description = "Name of the bucket. Bucket names are global, so it carries the account and the Region."
  type        = string
}

variable "region" {
  description = "Region of the bucket."
  type        = string
}

variable "cluster" {
  description = "EKS cluster that asked for the bucket, kept as a tag."
  type        = string
}

provider "aws" {
  region = var.region
}

resource "aws_s3_bucket" "this" {
  bucket        = var.bucket_name
  force_destroy = true

  tags = {
    "eksdemo.io/cluster" = var.cluster
    "eksdemo.io/example" = "opentofu"
  }
}

resource "aws_s3_bucket_public_access_block" "this" {
  bucket                  = aws_s3_bucket.this.id
  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

output "bucket_arn" {
  value = aws_s3_bucket.this.arn
}

output "bucket_region" {
  value = aws_s3_bucket.this.region
}
