package api

import (
	"net/http"

	"aimemory/internal/service"
)

func (a *Server) registerCatalogRoutes() {
	a.mux.HandleFunc("GET /api/v1/protocols", a.handleListProtocols)
	a.mux.HandleFunc("GET /api/v1/protocols/{id}", a.handleGetProtocol)
	a.mux.HandleFunc("GET /api/v1/registry", a.handleRegistry)
	a.mux.HandleFunc("POST /api/v1/channels", a.handleCreateChannel)
	a.mux.HandleFunc("PATCH /api/v1/channels/{id}", a.handleUpdateChannel)

	a.mux.HandleFunc("GET /api/v1/providers", a.handleListProviders)
	a.mux.HandleFunc("POST /api/v1/providers", a.handleCreateProvider)
	a.mux.HandleFunc("GET /api/v1/providers/{id}", a.handleGetProvider)
	a.mux.HandleFunc("PATCH /api/v1/providers/{id}", a.handleUpdateProvider)
	a.mux.HandleFunc("DELETE /api/v1/providers/{id}", a.handleDeleteProvider)

	a.mux.HandleFunc("GET /api/v1/models", a.handleListModels)
	a.mux.HandleFunc("POST /api/v1/models", a.handleCreateModel)
	a.mux.HandleFunc("GET /api/v1/models/{id}", a.handleGetModel)
	a.mux.HandleFunc("PATCH /api/v1/models/{id}", a.handleUpdateModel)
	a.mux.HandleFunc("DELETE /api/v1/models/{id}", a.handleDeleteModel)
	a.mux.HandleFunc("GET /api/v1/models/{id}/capabilities", a.handleListModelCapabilities)
	a.mux.HandleFunc("PUT /api/v1/models/{id}/capabilities", a.handleSetModelCapabilities)
	a.mux.HandleFunc("POST /api/v1/models/{id}/test", a.handleTestModelConnection)

	a.mux.HandleFunc("GET /api/v1/model-profiles", a.handleListProfiles)
	a.mux.HandleFunc("POST /api/v1/model-profiles", a.handleCreateProfile)
	a.mux.HandleFunc("GET /api/v1/model-profiles/{id}", a.handleGetProfile)
	a.mux.HandleFunc("PATCH /api/v1/model-profiles/{id}", a.handleUpdateProfile)
	a.mux.HandleFunc("DELETE /api/v1/model-profiles/{id}", a.handleDeleteProfile)
	a.mux.HandleFunc("POST /api/v1/model-profiles/{id}/duplicate", a.handleDuplicateProfile)
}

func (a *Server) handleListProtocols(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "model:read"); !ok {
		return
	}
	items, err := a.svc.ListProtocols(r.Context())
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *Server) handleGetProtocol(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "model:read"); !ok {
		return
	}
	p, err := a.svc.GetProtocol(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (a *Server) handleRegistry(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "model:read"); !ok {
		return
	}
	reg, err := a.svc.Registry(r.Context())
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, reg)
}

func (a *Server) handleCreateChannel(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "model:write"); !ok {
		return
	}
	var in service.ChannelInput
	if !decodeJSON(w, r, &in, 1<<20) {
		return
	}
	ch, err := a.svc.CreateChannel(r.Context(), in)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, ch)
}

func (a *Server) handleUpdateChannel(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "model:write"); !ok {
		return
	}
	var in service.ChannelUpdate
	if !decodeJSON(w, r, &in, 1<<20) {
		return
	}
	ch, err := a.svc.UpdateChannel(r.Context(), r.PathValue("id"), in)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, ch)
}

func (a *Server) handleListProviders(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "model:read"); !ok {
		return
	}
	items, err := a.svc.ListProviders(r.Context())
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *Server) handleGetProvider(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "model:read"); !ok {
		return
	}
	p, err := a.svc.GetProvider(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (a *Server) handleCreateProvider(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "model:write"); !ok {
		return
	}
	var in service.ProviderInput
	if !decodeJSON(w, r, &in, 1<<20) {
		return
	}
	p, err := a.svc.CreateProvider(r.Context(), in)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (a *Server) handleUpdateProvider(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "model:write"); !ok {
		return
	}
	var in service.ProviderUpdate
	if !decodeJSON(w, r, &in, 1<<20) {
		return
	}
	p, err := a.svc.UpdateProvider(r.Context(), r.PathValue("id"), in)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (a *Server) handleDeleteProvider(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "model:write"); !ok {
		return
	}
	id := r.PathValue("id")
	if err := a.svc.DeleteProvider(r.Context(), id); err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
}

func (a *Server) handleListModels(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "model:read"); !ok {
		return
	}
	items, err := a.svc.ListModels(r.Context(), r.URL.Query().Get("provider_id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *Server) handleGetModel(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "model:read"); !ok {
		return
	}
	m, err := a.svc.GetModel(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (a *Server) handleCreateModel(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "model:write"); !ok {
		return
	}
	var in service.ModelInput
	if !decodeJSON(w, r, &in, 4<<20) {
		return
	}
	m, err := a.svc.CreateModel(r.Context(), in)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, m)
}

func (a *Server) handleUpdateModel(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "model:write"); !ok {
		return
	}
	var in service.ModelUpdate
	if !decodeJSON(w, r, &in, 4<<20) {
		return
	}
	m, err := a.svc.UpdateModel(r.Context(), r.PathValue("id"), in)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (a *Server) handleDeleteModel(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "model:write"); !ok {
		return
	}
	id := r.PathValue("id")
	if err := a.svc.DeleteModel(r.Context(), id); err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
}

func (a *Server) handleListModelCapabilities(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "model:read"); !ok {
		return
	}
	id := r.PathValue("id")
	if _, err := a.svc.GetModel(r.Context(), id); err != nil {
		a.mapError(w, r, err)
		return
	}
	items, err := a.svc.ListModelCapabilities(r.Context(), id)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *Server) handleSetModelCapabilities(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "model:write"); !ok {
		return
	}
	var body struct {
		Capabilities []service.CapabilityInput `json:"capabilities"`
	}
	if !decodeJSON(w, r, &body, 4<<20) {
		return
	}
	m, err := a.svc.SetModelCapabilities(r.Context(), r.PathValue("id"), body.Capabilities)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (a *Server) handleListProfiles(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "model:read"); !ok {
		return
	}
	items, err := a.svc.ListProfiles(r.Context())
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *Server) handleGetProfile(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "model:read"); !ok {
		return
	}
	p, err := a.svc.GetProfile(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (a *Server) handleCreateProfile(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "model:write"); !ok {
		return
	}
	var in service.ProfileInput
	if !decodeJSON(w, r, &in, 2<<20) {
		return
	}
	p, err := a.svc.CreateProfile(r.Context(), in)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (a *Server) handleUpdateProfile(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "model:write"); !ok {
		return
	}
	var in service.ProfileUpdate
	if !decodeJSON(w, r, &in, 2<<20) {
		return
	}
	p, err := a.svc.UpdateProfile(r.Context(), r.PathValue("id"), in)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (a *Server) handleDeleteProfile(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "model:write"); !ok {
		return
	}
	id := r.PathValue("id")
	if err := a.svc.DeleteProfile(r.Context(), id); err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
}

func (a *Server) handleDuplicateProfile(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "model:write"); !ok {
		return
	}
	p, err := a.svc.DuplicateProfile(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}
