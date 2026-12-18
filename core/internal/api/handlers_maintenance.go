package api

import (
	"context"
	"net/http"
	"strings"
	"time"
)

func (a *Server) handleMaintenanceCleanupCache(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "settings:admin"); !ok {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 3*time.Minute)
	defer cancel()
	result, err := a.svc.CleanCache(ctx)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (a *Server) handleMaintenanceCleanupJunk(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "settings:admin"); !ok {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Minute)
	defer cancel()
	result, err := a.svc.CleanJunk(ctx)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (a *Server) handleMaintenancePruneModelProxy(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "settings:admin"); !ok {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 15*time.Minute)
	defer cancel()
	result, err := a.svc.PruneModelProxyRecords(ctx)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	a.dataVersion.Add(1)
	writeJSON(w, http.StatusOK, result)
}

func (a *Server) handleMaintenanceClearData(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "settings:admin"); !ok {
		return
	}
	var in struct {
		Confirm string `json:"confirm"`
	}
	if !decodeJSON(w, r, &in, 1<<20) {
		return
	}
	if strings.TrimSpace(in.Confirm) != "DELETE" {
		writeError(w, http.StatusBadRequest, "confirmation_required", "请输入 DELETE 确认清除业务数据", map[string]any{"field": "confirm"})
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Minute)
	defer cancel()
	result, err := a.svc.ClearBusinessData(ctx)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	a.dataVersion.Add(1)
	writeJSON(w, http.StatusOK, result)
}
