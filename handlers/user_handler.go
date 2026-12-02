package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/gorilla/mux"

	"go-microservice/models"
	"go-microservice/services"
	"go-microservice/utils"
)

type UserHandler struct {
	service *services.UserService
	logger  *utils.AuditLogger
}

func NewUserHandler(service *services.UserService, logger *utils.AuditLogger) *UserHandler {
	return &UserHandler{service: service, logger: logger}
}

func (h *UserHandler) List(w http.ResponseWriter, r *http.Request) {
	w, logResponse := logRequest(h.logger, w, r)
	defer logResponse()

	writeJSON(w, http.StatusOK, h.service.List())
}

func (h *UserHandler) Get(w http.ResponseWriter, r *http.Request) {
	w, logResponse := logRequest(h.logger, w, r)
	defer logResponse()

	id, ok := parseID(w, r)
	if !ok {
		return
	}
	user, err := h.service.Get(id)
	if errors.Is(err, services.ErrUserNotFound) {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to get user")
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (h *UserHandler) Create(w http.ResponseWriter, r *http.Request) {
	w, logResponse := logRequest(h.logger, w, r)
	defer logResponse()

	user, ok := decodeUser(w, r)
	if !ok {
		return
	}
	created, err := h.service.Create(r.Context(), user)
	if err != nil {
		h.logger.LogError("CREATE", err)
		writeError(w, http.StatusInternalServerError, "failed to create user")
		return
	}
	h.logger.LogUserOperation("CREATE", created)
	writeJSON(w, http.StatusCreated, created)
}

func (h *UserHandler) Update(w http.ResponseWriter, r *http.Request) {
	w, logResponse := logRequest(h.logger, w, r)
	defer logResponse()

	id, ok := parseID(w, r)
	if !ok {
		return
	}
	user, ok := decodeUser(w, r)
	if !ok {
		return
	}
	updated, err := h.service.Update(r.Context(), id, user)
	if errors.Is(err, services.ErrUserNotFound) {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	if err != nil {
		h.logger.LogError("UPDATE", err)
		writeError(w, http.StatusInternalServerError, "failed to update user")
		return
	}
	h.logger.LogUserOperation("UPDATE", updated)
	writeJSON(w, http.StatusOK, updated)
}

func (h *UserHandler) Delete(w http.ResponseWriter, r *http.Request) {
	w, logResponse := logRequest(h.logger, w, r)
	defer logResponse()

	id, ok := parseID(w, r)
	if !ok {
		return
	}
	user, err := h.service.Get(id)
	if errors.Is(err, services.ErrUserNotFound) {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to get user")
		return
	}
	err = h.service.Delete(r.Context(), id)
	if errors.Is(err, services.ErrUserNotFound) {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	if err != nil {
		h.logger.LogError("DELETE", err)
		writeError(w, http.StatusInternalServerError, "failed to delete user")
		return
	}
	h.logger.LogUserOperation("DELETE", user)
	w.WriteHeader(http.StatusNoContent)
}

func logRequest(logger *utils.AuditLogger, w http.ResponseWriter, r *http.Request) (http.ResponseWriter, func()) {
	if logger == nil {
		return w, func() {}
	}
	started := time.Now()
	logger.LogRequest(r)
	response := &responseWriter{ResponseWriter: w}
	return response, func() {
		if response.status != 0 {
			logger.LogResponse(r, response.status, time.Since(started), string(response.body))
		}
	}
}

type responseWriter struct {
	http.ResponseWriter
	status int
	body   []byte
}

func (w *responseWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *responseWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.ResponseWriter.WriteHeader(status)
		w.status = status
	}
}

func (w *responseWriter) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	n, err := w.ResponseWriter.Write(body)
	w.body = append(w.body, body[:n]...)
	return n, err
}

func parseID(w http.ResponseWriter, r *http.Request) (int, bool) {
	id, err := strconv.Atoi(mux.Vars(r)["id"])
	if err != nil || id < 1 {
		writeError(w, http.StatusBadRequest, "id must be a positive integer")
		return 0, false
	}
	return id, true
}

func decodeUser(w http.ResponseWriter, r *http.Request) (models.User, bool) {
	var input struct {
		ID    int    `json:"id"`
		Name  string `json:"name"`
		Email string `json:"email"`
	}
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	if err := decoder.Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return models.User{}, false
	}
	if err := ensureSingleJSONValue(decoder); err != nil {
		writeError(w, http.StatusBadRequest, "request body must contain one JSON object")
		return models.User{}, false
	}
	user := models.User{ID: input.ID, Name: input.Name, Email: input.Email}
	if err := user.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return models.User{}, false
	}
	return user, true
}

func ensureSingleJSONValue(decoder *json.Decoder) error {
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("extra JSON value")
		}
		return err
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
