# FIS Playground Items Service

Small serverless stack (HTTP API + Lambda Go + DynamoDB) meant for quick Fault Injection Simulator experiments. Everything is tagged `test=fis-playground` for easy targeting/cleanup.

## What gets created
- **HTTP API (v2)**: POST `/items` and GET `/items/{id}` routed to one Lambda proxy handler.
- **Lambda `playground-items-service`**: Go runtime, uses `TABLE_NAME` env var to talk to DynamoDB.
- **DynamoDB table**: Default name `PlaygroundItems`, on-demand billing, primary key `id` (string).
- **IAM role**: Basic logs + `GetItem`/`PutItem` on the table only.

## Deploy
Prereqs: AWS CLI + SAM CLI, Go 1.21+, and credentials targeting the playground account/region (e.g., `us-east-1`).

```sh
# Install dependencies (fetch modules) on first run
GO111MODULE=on go mod tidy

# Build the Lambda artifact (arm64) via SAM
sam build

# Deploy the stack (creates a packaging bucket automatically with --resolve-s3)
sam deploy \
  --stack-name fis-playground \
  --resolve-s3 \
  --capabilities CAPABILITY_NAMED_IAM \
  --region us-east-1 \
  --parameter-overrides TableName=PlaygroundItems EnvironmentTag=fis-playground
```
Outputs include the API endpoint URL.

## Destroy
```sh
aws cloudformation delete-stack --stack-name fis-playground --region us-east-1
```
Optionally delete the packaging bucket SAM created if `sam deploy` provisioned one for you.

## Testing the API
```sh
API_URL="https://<api-id>.execute-api.<region>.amazonaws.com"

# Create an item
curl -s -X POST "$API_URL/items" \
  -H 'Content-Type: application/json' \
  -d '{"name":"example item"}' | jq

# Fetch the item
ITEM_ID="<id-from-create-response>"
curl -s "$API_URL/items/$ITEM_ID" | jq
```

## Notes
- Routes are distinguished by `event.RouteKey` in the handler.
- DynamoDB operations use strongly consistent reads for GET and a conditional write (`attribute_not_exists(id)`) for create safety.
- Update `EnvironmentTag` parameter if you want a different tag value for grouping/cleanup.
