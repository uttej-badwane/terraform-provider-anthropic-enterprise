package mock

import (
	"net/http"
	"slices"
	"strings"

	"github.com/uttej-badwane/terraform-provider-anthropic-enterprise/internal/client"
)

func (s *Server) externalStorageRoutes() {
	p := base + "/external_storage"
	s.handle("GET "+p, s.listExternalStorage)
	s.handle("POST "+p, s.createExternalStorage)
	s.handle("GET "+p+"/{id}", s.getExternalStorage)
	s.handle("POST "+p+"/{id}", s.updateExternalStorage)
	s.handle("DELETE "+p+"/{id}", s.deleteExternalStorage)
	s.handle("POST "+p+"/{id}/activate", s.activateExternalStorage)
}

// requireBetaHeader answers 400 when the beta header is missing.
func requireBetaHeader(w http.ResponseWriter, r *http.Request, beta string) bool {
	if !strings.Contains(strings.Join(r.Header.Values("Anthropic-Beta"), ","), beta) {
		writeError(w, 400, "invalid_request_error", "anthropic-beta: "+beta+" is required")
		return false
	}
	return true
}

func (s *Server) requireExternalStorage(w http.ResponseWriter, r *http.Request) bool {
	return s.requireAdmin(w, r) && requireBetaHeader(w, r, client.BetaExternalStorage)
}

func (s *Server) findExternalStorage(id string) *client.ExternalStorage {
	for _, e := range s.store.externalStorage {
		if e.ID == id {
			return e
		}
	}
	return nil
}

func (s *Server) listExternalStorage(w http.ResponseWriter, r *http.Request) {
	if !s.requireExternalStorage(w, r) {
		return
	}
	out := []*client.ExternalStorage{}
	out = append(out, s.store.externalStorage...)
	tokenList(w, r, out)
}

func (s *Server) createExternalStorage(w http.ResponseWriter, r *http.Request) {
	if !s.requireExternalStorage(w, r) {
		return
	}
	var in client.ExternalStorageCreate
	if !decode(w, r, &in) {
		return
	}
	pc := in.ProviderConfig
	switch {
	case pc.Type == "aws" && (pc.AccountID == nil || len(*pc.AccountID) != 12):
		writeError(w, 400, "invalid_request_error", "provider_config.account_id must be a 12-digit AWS account id")
		return
	case pc.Type == "gcp" && (pc.ProjectNumber == nil || *pc.ProjectNumber == ""):
		writeError(w, 400, "invalid_request_error", "provider_config.project_number is required for gcp")
		return
	case pc.Type != "aws" && pc.Type != "gcp":
		writeError(w, 400, "invalid_request_error", "provider_config.type must be aws or gcp")
		return
	case pc.BucketName == "" || pc.Region == "":
		writeError(w, 400, "invalid_request_error", "provider_config.bucket_name and region are required")
		return
	}
	for _, e := range s.store.externalStorage {
		if e.ProviderConfig.Type == pc.Type && e.ProviderConfig.BucketName == pc.BucketName {
			writeError(w, 409, "invalid_request_error", "storage_already_registered")
			return
		}
	}
	e := &client.ExternalStorage{ID: s.nextID("estrg"), CreatedAt: now(), UpdatedAt: now(), DisplayName: in.DisplayName,
		ProviderConfig: pc, Status: client.ExternalStorageStatus{Type: "pending_configuration"}, Type: "external_storage",
		UserProfileID: in.UserProfileID}
	s.store.externalStorage = append(s.store.externalStorage, e)
	writeJSON(w, e)
}

func (s *Server) getExternalStorage(w http.ResponseWriter, r *http.Request) {
	if !s.requireExternalStorage(w, r) {
		return
	}
	e := s.findExternalStorage(r.PathValue("id"))
	if e == nil {
		notFound(w, "external_storage")
		return
	}
	writeJSON(w, e)
}

func (s *Server) updateExternalStorage(w http.ResponseWriter, r *http.Request) {
	if !s.requireExternalStorage(w, r) {
		return
	}
	e := s.findExternalStorage(r.PathValue("id"))
	if e == nil {
		notFound(w, "external_storage")
		return
	}
	var in client.ExternalStorageUpdate
	if !decode(w, r, &in) {
		return
	}
	e.DisplayName, e.UpdatedAt = in.DisplayName, now()
	writeJSON(w, e)
}

func (s *Server) deleteExternalStorage(w http.ResponseWriter, r *http.Request) {
	if !s.requireExternalStorage(w, r) {
		return
	}
	id := r.PathValue("id")
	for i, e := range s.store.externalStorage {
		if e.ID != id {
			continue
		}
		if e.Status.Type == "active" {
			writeError(w, 400, "invalid_request_error", "detach the storage from every workspace before deleting it")
			return
		}
		s.store.externalStorage = slices.Delete(s.store.externalStorage, i, i+1)
		writeJSON(w, map[string]string{"id": id, "type": "external_storage_deleted"})
		return
	}
	notFound(w, "external_storage")
}

func (s *Server) activateExternalStorage(w http.ResponseWriter, r *http.Request) {
	if !s.requireExternalStorage(w, r) {
		return
	}
	e := s.findExternalStorage(r.PathValue("id"))
	if e == nil {
		notFound(w, "external_storage")
		return
	}
	if e.Status.Type == "pending_configuration" {
		if strings.HasPrefix(e.ProviderConfig.BucketName, "unreachable") {
			writeError(w, 400, "invalid_request_error", "Anthropic could not reach the bucket; check its setup")
			return
		}
		e.Status = client.ExternalStorageStatus{Type: "available", Healthy: ptr(true), LastCheckedAt: ptr(now())}
		e.SetupTemplateVersion, e.UpdatedAt = ptr("2026-10-01"), now()
	}
	writeJSON(w, e)
}
