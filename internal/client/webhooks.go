package client

import (
	"context"
	"net/url"
)

// BetaWebhooks is the beta header every organization webhook request needs.
// Without it the API answers 404, as if the endpoints did not exist.
const BetaWebhooks = "webhooks-2026-10-07"

var betaWebhooks = withBeta(BetaWebhooks)

// OrganizationWebhookEndpoint is a webhook endpoint owned by the organization.
type OrganizationWebhookEndpoint struct {
	ID             string   `json:"id"`
	CreatedAt      string   `json:"created_at"`
	Description    string   `json:"description"`
	DisabledReason string   `json:"disabled_reason"`
	EnabledEvents  []string `json:"enabled_events"`
	Name           string   `json:"name"`
	State          string   `json:"state"`
	UpdatedAt      string   `json:"updated_at"`
	URL            string   `json:"url"`
}

// NewOrganizationWebhookEndpoint is the create response. It is the only
// response that carries the signing secret. The provider never keeps it, so
// no secret reaches Terraform state.
type NewOrganizationWebhookEndpoint struct {
	OrganizationWebhookEndpoint
	SigningSecret string `json:"signing_secret"`
}

// OrganizationWebhookEndpointCreate is the create body.
type OrganizationWebhookEndpointCreate struct {
	EnabledEvents []string `json:"enabled_events"`
	URL           string   `json:"url"`
	Description   *string  `json:"description,omitempty"`
	Name          *string  `json:"name,omitempty"`
}

// OrganizationWebhookEndpointUpdate is the update body. Only the fields sent
// change.
type OrganizationWebhookEndpointUpdate struct {
	Description   *string  `json:"description,omitempty"`
	EnabledEvents []string `json:"enabled_events,omitempty"`
	Name          *string  `json:"name,omitempty"`
	State         *string  `json:"state,omitempty"`
	URL           *string  `json:"url,omitempty"`
}

func webhookPath(id string) string { return orgPath + "/webhooks/" + url.PathEscape(id) }

// ListOrganizationWebhooks lists the organization's webhook endpoints.
func (c *Client) ListOrganizationWebhooks(ctx context.Context) ([]OrganizationWebhookEndpoint, error) {
	return listCursor[OrganizationWebhookEndpoint](ctx, c, CredAdmin, orgPath+"/webhooks", nil, betaWebhooks)
}

// CreateOrganizationWebhook creates an endpoint and returns its signing secret.
func (c *Client) CreateOrganizationWebhook(ctx context.Context, in OrganizationWebhookEndpointCreate) (*NewOrganizationWebhookEndpoint, error) {
	var out NewOrganizationWebhookEndpoint
	if err := c.create(ctx, CredAdmin, orgPath+"/webhooks", in, &out, betaWebhooks); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetOrganizationWebhook returns one endpoint.
func (c *Client) GetOrganizationWebhook(ctx context.Context, id string) (*OrganizationWebhookEndpoint, error) {
	var out OrganizationWebhookEndpoint
	if err := c.get(ctx, CredAdmin, webhookPath(id), nil, &out, betaWebhooks); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateOrganizationWebhook changes the fields set in the body.
func (c *Client) UpdateOrganizationWebhook(ctx context.Context, id string, in OrganizationWebhookEndpointUpdate) (*OrganizationWebhookEndpoint, error) {
	var out OrganizationWebhookEndpoint
	if err := c.post(ctx, CredAdmin, webhookPath(id), in, &out, betaWebhooks); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteOrganizationWebhook deletes an endpoint.
func (c *Client) DeleteOrganizationWebhook(ctx context.Context, id string) error {
	return c.delete(ctx, CredAdmin, webhookPath(id), betaWebhooks)
}
