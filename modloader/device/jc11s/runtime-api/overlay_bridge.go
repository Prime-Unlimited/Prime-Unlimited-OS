package main

import (
	"net/http"
	"path/filepath"
)

func overlayBridgeCapable(id string, spec *serviceSpec) bool {
	return spec != nil && (spec.Capability == "deck-telemetry" || spec.Capability == "deck-audio" ||
		(id == "prime-link" && spec.Capability == "prime-link-audio"))
}

// The trusted OverlayHost may hand a service's scoped broker token only to
// its matching enabled deck-telemetry overlay. Package QML never sees the
// root mutation token.
func (s *server) handleOverlayBridgeToken(w http.ResponseWriter, r *http.Request, id string) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet || !modIDPattern.MatchString(id) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid bridge request"})
		return
	}
	if !s.authorized(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "trusted UI authorization required"})
		return
	}
	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()
	state, err := loadRegistry(filepath.Join(s.root, "registry", "state.json"))
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "registry unavailable"})
		return
	}
	item, ok := state.Mods[id]
	safety, safetyErr := loadSafetyState(s.root)
	if safetyErr != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "safety state unavailable"})
		return
	}
	if !ok || !item.Enabled || item.Overlay == "" || !overlayBridgeCapable(id, item.Service) || safety.SafeMode || safety.Mods[id].Quarantined || !s.serviceApproved(item) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "bridge unavailable"})
		return
	}
	record, err := loadServiceRecord(s.root, id)
	if err != nil || record.PackageSHA256 != item.PackageSHA256 || len(record.Credentials.BrokerToken) != 64 {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "bridge credentials unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"token": record.Credentials.BrokerToken})
}
