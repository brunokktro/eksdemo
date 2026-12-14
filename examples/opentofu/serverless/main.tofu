# The module of `eksdemo install example-opentofu`: a small serverless application.
#
#   client -> Amazon API Gateway (HTTP API) -> AWS Lambda -> Amazon DynamoDB
#
# Every request is saved as an item of the table, and the answer says what was saved and how many items the
# table has. The file ends in .tofu, which only OpenTofu reads: Terraform would find an empty module here.

terraform {
  required_version = ">= 1.8.0"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = ">= 5.0"
    }
  }
}

variable "name" {
  description = "Name of the table, the function, its role and the API. It starts with eksdemo-tofu-, the prefix that the IAM role of the runner allows."
  type        = string
}

variable "region" {
  description = "Region of the application."
  type        = string
}

variable "cluster" {
  description = "EKS cluster that asked for the application, kept as a tag."
  type        = string
}

provider "aws" {
  region = var.region

  default_tags {
    tags = {
      "eksdemo.io/cluster" = var.cluster
      "eksdemo.io/example" = "opentofu"
    }
  }
}

# ------------------------------------------------------------------ data

resource "aws_dynamodb_table" "messages" {
  name         = var.name
  billing_mode = "PAY_PER_REQUEST"
  hash_key     = "id"

  attribute {
    name = "id"
    type = "S"
  }

  # Items remove themselves after a day: the function writes the time in "expires".
  ttl {
    attribute_name = "expires"
    enabled        = true
  }
}

# ------------------------------------------------------------------ function

# Created here, and not by Lambda at the first request, so that a destroy removes it too.
resource "aws_cloudwatch_log_group" "function" {
  name              = "/aws/lambda/${var.name}"
  retention_in_days = 1
}

resource "aws_iam_role" "function" {
  name = var.name

  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect    = "Allow"
      Action    = "sts:AssumeRole"
      Principal = { Service = "lambda.amazonaws.com" }
    }]
  })
}

# What the function may do: write and count the items of its table, and write its own log.
resource "aws_iam_role_policy" "function" {
  name = "table-and-log"
  role = aws_iam_role.function.id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Effect   = "Allow"
        Action   = ["dynamodb:PutItem", "dynamodb:Scan"]
        Resource = aws_dynamodb_table.messages.arn
      },
      {
        Effect   = "Allow"
        Action   = ["logs:CreateLogStream", "logs:PutLogEvents"]
        Resource = "${aws_cloudwatch_log_group.function.arn}:*"
      },
    ]
  })
}

# lambda.zip holds handler.py, the file next to this one. build-zip.py builds it.
resource "aws_lambda_function" "api" {
  function_name    = var.name
  role             = aws_iam_role.function.arn
  runtime          = "python3.13"
  handler          = "handler.handler"
  filename         = "${path.module}/lambda.zip"
  source_code_hash = filebase64sha256("${path.module}/lambda.zip")
  memory_size      = 128
  timeout          = 5

  environment {
    variables = {
      TABLE = aws_dynamodb_table.messages.name
    }
  }

  depends_on = [aws_cloudwatch_log_group.function, aws_iam_role_policy.function]
}

# ------------------------------------------------------------------ API

resource "aws_apigatewayv2_api" "http" {
  name          = var.name
  protocol_type = "HTTP"
}

resource "aws_apigatewayv2_integration" "function" {
  api_id                 = aws_apigatewayv2_api.http.id
  integration_type       = "AWS_PROXY"
  integration_uri        = aws_lambda_function.api.invoke_arn
  payload_format_version = "2.0"
}

resource "aws_apigatewayv2_route" "default" {
  api_id    = aws_apigatewayv2_api.http.id
  route_key = "$default"
  target    = "integrations/${aws_apigatewayv2_integration.function.id}"
}

# The API has no authentication, so that a demo can call it with curl. The throttle keeps a stranger who finds
# the address from writing more than a few items a second.
resource "aws_apigatewayv2_stage" "default" {
  api_id      = aws_apigatewayv2_api.http.id
  name        = "$default"
  auto_deploy = true

  default_route_settings {
    throttling_burst_limit = 5
    throttling_rate_limit  = 2
  }
}

resource "aws_lambda_permission" "api" {
  statement_id  = "AllowApiGateway"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.api.function_name
  principal     = "apigateway.amazonaws.com"
  source_arn    = "${aws_apigatewayv2_api.http.execution_arn}/*/*"
}

# ------------------------------------------------------------------ outputs

output "api_url" {
  description = "Address of the API. Call it with curl."
  value       = aws_apigatewayv2_api.http.api_endpoint
}

output "table_name" {
  value = aws_dynamodb_table.messages.name
}

output "function_name" {
  value = aws_lambda_function.api.function_name
}
