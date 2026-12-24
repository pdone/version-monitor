package api

import "net/http"

func (a *API) handleAuthCheck(w http.ResponseWriter, r *http.Request) {
	password, err := a.getAccessPassword()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{
		"required":      password != "",
		"authenticated": a.isAuthenticatedWithPassword(r, password),
	})
}

func (a *API) handleAuthVerify(w http.ResponseWriter, r *http.Request) {
	raw, err := readJSON(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid JSON"})
		return
	}
	obj, ok := raw.(map[string]any)
	if !ok {
		obj = map[string]any{}
	}

	password, ok := obj["password"].(string)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Password is required"})
		return
	}

	storedPassword, err := a.getAccessPassword()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	if storedPassword == "" {
		writeJSON(w, http.StatusOK, map[string]bool{"success": true})
		return
	}

	if !safeEqualStrings(password, storedPassword) {
		writeJSON(w, http.StatusOK, map[string]bool{"success": false})
		return
	}

	remember, _ := obj["remember"].(bool)
	setAuthCookie(w, r, storedPassword, remember)
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

func (a *API) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	clearAuthCookie(w, r)
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}
