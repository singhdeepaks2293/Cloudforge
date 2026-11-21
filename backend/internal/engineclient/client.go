package engineclient

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"

	cloudforgev1 "github.com/cloudforge/cloudforge/backend/internal/gen/cloudforge/v1"
)

const engineServiceName = "cloudforge.v1.NetworkEngine"

var (
	ErrEngineUnavailable = errors.New("infrastructure engine is unavailable")
	ErrEngineNotServing  = errors.New("infrastructure engine reports NOT_SERVING")
)

// Client is the Go control plane's typed client for the Rust engine.
type Client struct {
	conn    *grpc.ClientConn
	engine  cloudforgev1.NetworkEngineClient
	health  grpc_health_v1.HealthClient
	timeout time.Duration
}

// New dials the engine lazily. Connectivity is verified by Health.
func New(target string, timeout time.Duration) (*Client, error) {
	conn, err := grpc.NewClient(target,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(4<<20)),
	)
	if err != nil {
		return nil, fmt.Errorf("create engine client: %w", err)
	}
	return &Client{
		conn:    conn,
		engine:  cloudforgev1.NewNetworkEngineClient(conn),
		health:  grpc_health_v1.NewHealthClient(conn),
		timeout: timeout,
	}, nil
}

func (c *Client) Close() error { return c.conn.Close() }

func (c *Client) callContext(ctx context.Context, requestID string) (context.Context, context.CancelFunc) {
	if requestID == "" {
		requestID = uuid.NewString()
	}
	ctx = metadata.AppendToOutgoingContext(ctx, "x-request-id", requestID)
	return context.WithTimeout(ctx, c.timeout)
}

// Health checks the engine health service with bounded retries.
func (c *Client) Health(ctx context.Context, requestID string) error {
	var lastErr error
	backoff := 150 * time.Millisecond
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(backoff):
			}
			backoff *= 2
		}

		callCtx, cancel := c.callContext(ctx, requestID)
		response, err := c.health.Check(callCtx, &grpc_health_v1.HealthCheckRequest{
			Service: engineServiceName,
		})
		cancel()
		if err == nil {
			if response.GetStatus() != grpc_health_v1.HealthCheckResponse_SERVING {
				return ErrEngineNotServing
			}
			return nil
		}
		lastErr = err
	}
	return fmt.Errorf("%w: %v", ErrEngineUnavailable, lastErr)
}

// Info returns engine identity, privilege state and capabilities.
func (c *Client) Info(ctx context.Context, requestID string) (*cloudforgev1.GetEngineInfoResponse, error) {
	callCtx, cancel := c.callContext(ctx, requestID)
	defer cancel()
	response, err := c.engine.GetEngineInfo(callCtx, &cloudforgev1.GetEngineInfoRequest{})
	if err != nil {
		return nil, fmt.Errorf("engine info: %w", err)
	}
	return response, nil
}

// NetworkSpec and SubnetSpec mirror the validation request without exposing
// generated protobuf types to the HTTP layer.
type NetworkSpec struct {
	Name string `json:"name"`
	CIDR string `json:"cidr"`
}

type SubnetSpec struct {
	Name        string `json:"name"`
	NetworkName string `json:"network_name"`
	CIDR        string `json:"cidr"`
}

// ValidationIssue is a structured finding from the engine.
type ValidationIssue struct {
	Severity string `json:"severity"`
	Code     string `json:"code"`
	Message  string `json:"message"`
	Resource string `json:"resource"`
}

type ValidationResult struct {
	Valid  bool              `json:"valid"`
	Issues []ValidationIssue `json:"issues"`
}

// ValidateNetwork asks the Rust engine to validate a declared layout. This
// performs no host mutation.
func (c *Client) ValidateNetwork(
	ctx context.Context,
	tenantID, labID, requestID string,
	networks []NetworkSpec,
	subnets []SubnetSpec,
) (ValidationResult, error) {
	request := &cloudforgev1.ValidateNetworkRequest{
		Context: &cloudforgev1.RequestContext{
			TenantId:  tenantID,
			LabId:     labID,
			RequestId: requestID,
		},
	}
	for _, network := range networks {
		request.Networks = append(request.Networks, &cloudforgev1.NetworkSpec{
			Name: network.Name,
			Cidr: network.CIDR,
		})
	}
	for _, subnet := range subnets {
		request.Subnets = append(request.Subnets, &cloudforgev1.SubnetSpec{
			Name:        subnet.Name,
			NetworkName: subnet.NetworkName,
			Cidr:        subnet.CIDR,
		})
	}

	callCtx, cancel := c.callContext(ctx, requestID)
	defer cancel()

	response, err := c.engine.ValidateNetwork(callCtx, request)
	if err != nil {
		return ValidationResult{}, fmt.Errorf("validate network: %w", err)
	}

	result := ValidationResult{Valid: response.GetValid(), Issues: []ValidationIssue{}}
	for _, issue := range response.GetIssues() {
		result.Issues = append(result.Issues, ValidationIssue{
			Severity: severityName(issue.GetSeverity()),
			Code:     issue.GetCode(),
			Message:  issue.GetMessage(),
			Resource: issue.GetResource(),
		})
	}
	return result, nil
}

func severityName(value cloudforgev1.ValidationSeverity) string {
	switch value {
	case cloudforgev1.ValidationSeverity_VALIDATION_SEVERITY_INFO:
		return "INFO"
	case cloudforgev1.ValidationSeverity_VALIDATION_SEVERITY_WARNING:
		return "WARNING"
	case cloudforgev1.ValidationSeverity_VALIDATION_SEVERITY_ERROR:
		return "ERROR"
	default:
		return "UNSPECIFIED"
	}
}
