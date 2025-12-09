package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/google/uuid"
)

type item struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CreatedAt string `json:"createdAt"`
}

type createRequest struct {
	Name string `json:"name"`
}

type errorResponse struct {
	Message string `json:"message"`
}

var (
	tableName string
	db        *dynamodb.Client
)

func main() {
	lambda.Start(handler)
}

func handler(ctx context.Context, event events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	switch event.RouteKey {
	case "POST /items":
		return handleCreate(ctx, event)
	case "GET /items/{id}":
		return handleGet(ctx, event)
	default:
		return clientError(http.StatusNotFound, "route not found"), nil
	}
}

func handleCreate(ctx context.Context, event events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	var req createRequest
	if err := json.Unmarshal([]byte(event.Body), &req); err != nil {
		return clientError(http.StatusBadRequest, "invalid JSON body"), nil
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		return clientError(http.StatusBadRequest, "name is required"), nil
	}

	item := item{
		ID:        uuid.NewString(),
		Name:      name,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}

	av, err := attributevalue.MarshalMap(item)
	if err != nil {
		return serverError(err), nil
	}

	condition := "attribute_not_exists(id)"
	_, err = db.PutItem(ctx, &dynamodb.PutItemInput{
		TableName:           &tableName,
		Item:                av,
		ConditionExpression: &condition,
	})
	if err != nil {
		return serverError(err), nil
	}

	return respond(http.StatusCreated, item), nil
}

func handleGet(ctx context.Context, event events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	id := strings.TrimSpace(event.PathParameters["id"])
	if id == "" {
		return clientError(http.StatusBadRequest, "id is required"), nil
	}

	consistentRead := true
	res, err := db.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: &tableName,
		Key: map[string]types.AttributeValue{
			"id": &types.AttributeValueMemberS{Value: id},
		},
		ConsistentRead: &consistentRead,
	})
	if err != nil {
		return serverError(err), nil
	}

	if res.Item == nil {
		return clientError(http.StatusNotFound, fmt.Sprintf("item %s not found", id)), nil
	}

	var found item
	if err := attributevalue.UnmarshalMap(res.Item, &found); err != nil {
		return serverError(err), nil
	}

	return respond(http.StatusOK, found), nil
}

func respond(status int, body interface{}) events.APIGatewayV2HTTPResponse {
	payload, err := json.Marshal(body)
	if err != nil {
		log.Printf("failed to marshal response: %v", err)
		return events.APIGatewayV2HTTPResponse{
			StatusCode: http.StatusInternalServerError,
			Headers:    map[string]string{"Content-Type": "application/json"},
			Body:       `{"message":"internal server error"}`,
		}
	}

	return events.APIGatewayV2HTTPResponse{
		StatusCode: status,
		Headers: map[string]string{
			"Content-Type": "application/json",
		},
		Body: string(payload),
	}
}

func clientError(status int, message string) events.APIGatewayV2HTTPResponse {
	if status < 400 || status > 499 {
		status = http.StatusBadRequest
	}
	return respond(status, errorResponse{Message: message})
}

func serverError(err error) events.APIGatewayV2HTTPResponse {
	log.Printf("internal error: %v", err)
	return respond(http.StatusInternalServerError, errorResponse{Message: "internal server error"})
}

func init() {
	tableName = os.Getenv("TABLE_NAME")
	if tableName == "" {
		log.Fatal("TABLE_NAME environment variable is required")
	}

	cfg, err := config.LoadDefaultConfig(context.Background())
	if err != nil {
		log.Fatalf("unable to load AWS config: %v", err)
	}

	db = dynamodb.NewFromConfig(cfg)
}
