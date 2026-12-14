"""The function behind the API of the OpenTofu example.

Every request is saved as an item of the DynamoDB table, and the answer says what was saved and how many
items the table has. Call it with: curl "<api_url>/?message=hello"
"""
import json
import os
import time
import uuid

import boto3

table = boto3.resource("dynamodb").Table(os.environ["TABLE"])

# An item removes itself a day after it was written (the table has a TTL on "expires").
KEEP_SECONDS = 24 * 60 * 60


def handler(event, context):
    params = event.get("queryStringParameters") or {}
    now = int(time.time())
    item = {
        "id": str(uuid.uuid4()),
        "message": (params.get("message") or "hello")[:200],
        "created": now,
        "expires": now + KEEP_SECONDS,
    }
    table.put_item(Item=item)

    body = {
        "saved": item,
        "items_in_table": table.scan(Select="COUNT")["Count"],
        "answered_by": "AWS Lambda, created by OpenTofu",
    }
    return {"statusCode": 200, "headers": {"content-type": "application/json"}, "body": json.dumps(body)}
