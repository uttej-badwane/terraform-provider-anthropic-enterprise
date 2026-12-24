package client

import (
	"context"
	"net/url"
)

// BetaExternalStorage is the beta header for External Storage.
const BetaExternalStorage = "efs-2026-10-01"

var betaExternalStorage = withBeta(BetaExternalStorage)

// ExternalStorage is a bucket in the organization's own cloud account.
type ExternalStorage struct {
	ID                   string                `json:"id"`
	CreatedAt            string                `json:"created_at"`
	DisplayName          *string               `json:"display_name"`
	ProviderConfig       StorageProviderConfig `json:"provider_config"`
	SetupTemplateVersion *string               `json:"setup_template_version"`
	Status               ExternalStorageStatus `json:"status"`
	Type                 string                `json:"type"`
	UpdatedAt            string                `json:"updated_at"`
	UserProfileID        *string               `json:"user_profile_id"`
}

// StorageProviderConfig is an S3 (aws) or Cloud Storage (gcp) bucket.
type StorageProviderConfig struct {
	Type          string  `json:"type"`
	BucketName    string  `json:"bucket_name"`
	Region        string  `json:"region"`
	AccountID     *string `json:"account_id,omitempty"`
	ProjectNumber *string `json:"project_number,omitempty"`
}

// ExternalStorageStatus is status. Health fields are absent while pending.
type ExternalStorageStatus struct {
	Type           string  `json:"type"`
	Healthy        *bool   `json:"healthy,omitempty"`
	LastCheckedAt  *string `json:"last_checked_at,omitempty"`
	RemovalStarted *bool   `json:"removal_started,omitempty"`
}

// ExternalStorageCreate is the create body.
type ExternalStorageCreate struct {
	ProviderConfig StorageProviderConfig `json:"provider_config"`
	DisplayName    *string               `json:"display_name,omitempty"`
	UserProfileID  *string               `json:"user_profile_id,omitempty"`
}

// ExternalStorageUpdate is the update body: display_name, where null clears it.
type ExternalStorageUpdate struct {
	DisplayName *string `json:"display_name"`
}

func externalStoragePath(id string) string {
	return orgPath + "/external_storage/" + url.PathEscape(id)
}

// ListExternalStorage lists the organization's External Storage.
func (c *Client) ListExternalStorage(ctx context.Context) ([]ExternalStorage, error) {
	return listToken[ExternalStorage](ctx, c, CredAdmin, orgPath+"/external_storage", nil, betaExternalStorage)
}

// CreateExternalStorage registers a bucket. It starts pending_configuration.
func (c *Client) CreateExternalStorage(ctx context.Context, in ExternalStorageCreate) (*ExternalStorage, error) {
	var out ExternalStorage
	if err := c.create(ctx, CredAdmin, orgPath+"/external_storage", in, &out, betaExternalStorage); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetExternalStorage returns one External Storage.
func (c *Client) GetExternalStorage(ctx context.Context, id string) (*ExternalStorage, error) {
	var out ExternalStorage
	if err := c.get(ctx, CredAdmin, externalStoragePath(id), nil, &out, betaExternalStorage); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateExternalStorage renames External Storage, or clears its name.
func (c *Client) UpdateExternalStorage(ctx context.Context, id string, in ExternalStorageUpdate) (*ExternalStorage, error) {
	var out ExternalStorage
	if err := c.post(ctx, CredAdmin, externalStoragePath(id), in, &out, betaExternalStorage); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteExternalStorage deletes External Storage, or starts removing it.
func (c *Client) DeleteExternalStorage(ctx context.Context, id string) error {
	return c.delete(ctx, CredAdmin, externalStoragePath(id), betaExternalStorage)
}

// ActivateExternalStorage verifies pending storage and makes it available.
func (c *Client) ActivateExternalStorage(ctx context.Context, id string) (*ExternalStorage, error) {
	var out ExternalStorage
	if err := c.post(ctx, CredAdmin, externalStoragePath(id)+"/activate", nil, &out, betaExternalStorage); err != nil {
		return nil, err
	}
	return &out, nil
}
