package httpapi

import (
	"net/http"
	"time"

	"carsharing/internal/access"
	"carsharing/internal/accounts"
	"carsharing/internal/apperr"
)

func (h *handler) register(w http.ResponseWriter, r *http.Request) {
	var input accounts.RegisterInput
	if !h.decodeJSON(w, r, &input) {
		return
	}
	user, err := h.accounts.Register(r.Context(), input)
	h.writeResult(w, r, http.StatusCreated, user, err)
}

func (h *handler) login(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !h.decodeJSON(w, r, &input) {
		return
	}
	session, err := h.accounts.Login(r.Context(), input.Email, input.Password)
	if err != nil {
		h.writeApplicationError(w, r, err)
		return
	}
	h.setSessionCookie(w, session)
	h.writeJSON(w, r, http.StatusOK, struct {
		User      accounts.User `json:"user"`
		ExpiresAt time.Time     `json:"expires_at"`
	}{session.User, session.ExpiresAt})
}

func (h *handler) setSessionCookie(w http.ResponseWriter, session accounts.Session) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookieName, Value: session.Token, Path: "/",
		HttpOnly: true, Secure: h.cookieSecure, SameSite: http.SameSiteLaxMode,
		MaxAge: int(h.sessionTTL / time.Second), Expires: session.ExpiresAt,
	})
}

func (h *handler) logout(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(sessionCookieName)
	if err == nil {
		if err := h.accounts.Logout(r.Context(), cookie.Value); err != nil {
			h.writeApplicationError(w, r, err)
			return
		}
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookieName, Path: "/", HttpOnly: true, Secure: h.cookieSecure, SameSite: http.SameSiteLaxMode, MaxAge: -1, Expires: time.Unix(1, 0)})
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) me(w http.ResponseWriter, r *http.Request) {
	h.writeJSON(w, r, http.StatusOK, currentUser(r))
}

func (h *handler) updateProfile(w http.ResponseWriter, r *http.Request) {
	var input accounts.ProfileInput
	if !h.decodeJSON(w, r, &input) {
		return
	}
	user, err := h.accounts.UpdateProfile(r.Context(), currentActor(r), input)
	h.writeResult(w, r, http.StatusOK, user, err)
}

func (h *handler) createStaff(w http.ResponseWriter, r *http.Request) {
	var input accounts.StaffInput
	if !h.decodeJSON(w, r, &input) {
		return
	}
	user, err := h.accounts.CreateStaff(r.Context(), currentActor(r), input)
	h.writeResult(w, r, http.StatusCreated, user, err)
}

func (h *handler) listStaff(w http.ResponseWriter, r *http.Request) { h.listAccounts(w, r, true) }

func (h *handler) listClients(w http.ResponseWriter, r *http.Request) { h.listAccounts(w, r, false) }

func (h *handler) listAccounts(w http.ResponseWriter, r *http.Request, staff bool) {
	extra := []string{"is_active"}
	if staff {
		extra = append(extra, "role")
	}
	query, ok := h.listQuery(w, r, extra...)
	if !ok {
		return
	}
	active, ok := h.boolQuery(w, r, "is_active")
	if !ok {
		return
	}
	result, err := h.accounts.ListUsers(r.Context(), currentActor(r), accounts.UserFilter{Query: query, Role: access.Role(r.URL.Query().Get("role")), IsActive: active}, staff)
	h.writeResult(w, r, http.StatusOK, result, err)
}

func (h *handler) getStaff(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	user, err := h.accounts.GetStaff(r.Context(), currentActor(r), id)
	h.writeResult(w, r, http.StatusOK, user, err)
}

func (h *handler) updateStaff(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	var input accounts.StaffUpdate
	if !h.decodeJSON(w, r, &input) {
		return
	}
	user, err := h.accounts.UpdateStaff(r.Context(), currentActor(r), id, input)
	h.writeResult(w, r, http.StatusOK, user, err)
}

func (h *handler) disableStaff(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	_, err := h.accounts.SetActive(r.Context(), currentActor(r), id, false, true)
	h.writeResult(w, r, http.StatusNoContent, nil, err)
}

func (h *handler) setClientActive(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	var input struct {
		IsActive *bool `json:"is_active"`
	}
	if !h.decodeJSON(w, r, &input) {
		return
	}
	if input.IsActive == nil {
		h.writeApplicationError(w, r, apperr.Validation("is_active"))
		return
	}
	user, err := h.accounts.SetActive(r.Context(), currentActor(r), id, *input.IsActive, false)
	h.writeResult(w, r, http.StatusOK, user, err)
}
