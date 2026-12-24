package client

import (
	"context"
	"net/url"
)

// TelemetryDestination is an OpenTelemetry (OTLP/HTTP) destination.
type TelemetryDestination struct {
	ID             string                        `json:"id"`
	CreatedAt      string                        `json:"created_at"`
	DeliveryHealth TelemetryDeliveryHealth       `json:"delivery_health"`
	DisplayName    *string                       `json:"display_name"`
	EndpointURL    string                        `json:"endpoint_url"`
	HeaderNames    []string                      `json:"header_names"`
	State          TelemetryDestinationState     `json:"state"`
	Traces         TelemetryDestinationTraces    `json:"traces"`
	Type           string                        `json:"type"`
	UpdatedAt      string                        `json:"updated_at"`
	Workspaces     TelemetryDestinationWorkspace `json:"workspaces"`
}

// TelemetryDeliveryHealth is delivery_health.
type TelemetryDeliveryHealth struct {
	Traces TelemetrySignalHealth `json:"traces"`
}

// TelemetrySignalHealth is delivery_health.traces.
type TelemetrySignalHealth struct {
	LastError     *string `json:"last_error"`
	LastErrorAt   *string `json:"last_error_at"`
	LastSuccessAt *string `json:"last_success_at"`
}

// TelemetryDestinationState is state: enabled, or disabled with a reason.
type TelemetryDestinationState struct {
	Type   string     `json:"type"`
	Reason *TypedOnly `json:"reason,omitempty"`
}

// TypedOnly is an object whose only field is its type.
type TypedOnly struct {
	Type string `json:"type"`
}

// TelemetryDestinationTraces is traces, on reads and in requests.
type TelemetryDestinationTraces struct {
	ContentMode     *string     `json:"content_mode,omitempty"`
	Enabled         *bool       `json:"enabled,omitempty"`
	EndpointURL     Opt[string] `json:"endpoint_url,omitzero"`
	MaxContentBytes Opt[int64]  `json:"max_content_bytes,omitzero"`
}

// TelemetryDestinationWorkspace is workspaces: all, include or exclude.
// WorkspaceIDs is sent only in requests; reads list them separately.
type TelemetryDestinationWorkspace struct {
	Type         string   `json:"type"`
	WorkspaceIDs []string `json:"workspace_ids,omitempty"`
}

// TelemetryDestinationCreate is the create body.
type TelemetryDestinationCreate struct {
	EndpointURL string                        `json:"endpoint_url"`
	Workspaces  TelemetryDestinationWorkspace `json:"workspaces"`
	DisplayName *string                       `json:"display_name,omitempty"`
	Headers     map[string]string             `json:"headers,omitempty"`
	Traces      *TelemetryDestinationTraces   `json:"traces,omitempty"`
}

// TelemetryDestinationUpdate is the update body. Headers merge by name: a nil
// value removes that header.
type TelemetryDestinationUpdate struct {
	DisplayName Opt[string]                    `json:"display_name,omitzero"`
	EndpointURL *string                        `json:"endpoint_url,omitempty"`
	Headers     map[string]*string             `json:"headers,omitempty"`
	State       *TypedOnly                     `json:"state,omitempty"`
	Traces      *TelemetryDestinationTraces    `json:"traces,omitempty"`
	Workspaces  *TelemetryDestinationWorkspace `json:"workspaces,omitempty"`
}

// TelemetryDestinationWorkspaceEntry is one workspace on a destination's list.
type TelemetryDestinationWorkspaceEntry struct {
	CreatedAt              string `json:"created_at"`
	TelemetryDestinationID string `json:"telemetry_destination_id"`
	Type                   string `json:"type"`
	WorkspaceID            string `json:"workspace_id"`
}

func telemetryPath(id string) string {
	return orgPath + "/telemetry_destinations/" + url.PathEscape(id)
}

// ListTelemetryDestinations lists the organization's destinations.
func (c *Client) ListTelemetryDestinations(ctx context.Context) ([]TelemetryDestination, error) {
	return listToken[TelemetryDestination](ctx, c, CredAdmin, orgPath+"/telemetry_destinations", nil)
}

// CreateTelemetryDestination registers a destination.
func (c *Client) CreateTelemetryDestination(ctx context.Context, in TelemetryDestinationCreate) (*TelemetryDestination, error) {
	var out TelemetryDestination
	if err := c.create(ctx, CredAdmin, orgPath+"/telemetry_destinations", in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetTelemetryDestination returns one destination.
func (c *Client) GetTelemetryDestination(ctx context.Context, id string) (*TelemetryDestination, error) {
	var out TelemetryDestination
	if err := c.get(ctx, CredAdmin, telemetryPath(id), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateTelemetryDestination changes the fields set in the body.
func (c *Client) UpdateTelemetryDestination(ctx context.Context, id string, in TelemetryDestinationUpdate) (*TelemetryDestination, error) {
	var out TelemetryDestination
	if err := c.post(ctx, CredAdmin, telemetryPath(id), in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteTelemetryDestination deletes a destination.
func (c *Client) DeleteTelemetryDestination(ctx context.Context, id string) error {
	return c.delete(ctx, CredAdmin, telemetryPath(id))
}

// ListTelemetryDestinationWorkspaces lists the workspaces on a destination's
// include or exclude list. It is empty for type all.
func (c *Client) ListTelemetryDestinationWorkspaces(ctx context.Context, id string) ([]TelemetryDestinationWorkspaceEntry, error) {
	return listToken[TelemetryDestinationWorkspaceEntry](ctx, c, CredAdmin, telemetryPath(id)+"/workspaces", nil)
}
