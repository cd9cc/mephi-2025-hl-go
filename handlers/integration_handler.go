package handlers

import (
	"errors"
	"net/http"

	"go-microservice/services"
	"go-microservice/utils"
)

type IntegrationHandler struct {
	service *services.IntegrationService
	logger  *utils.AuditLogger
}

func NewIntegrationHandler(service *services.IntegrationService, logger *utils.AuditLogger) *IntegrationHandler {
	return &IntegrationHandler{service: service, logger: logger}
}

func (h *IntegrationHandler) UploadAvatar(w http.ResponseWriter, r *http.Request) {
	w, logResponse := logRequest(h.logger, w, r)
	defer logResponse()

	id, ok := parseID(w, r)
	if !ok {
		return
	}

	const multipartOverhead = 64 << 10
	r.Body = http.MaxBytesReader(w, r.Body, services.MaxAvatarSize+multipartOverhead)
	err := r.ParseMultipartForm(1 << 20)
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "avatar upload exceeds request size limit")
			return
		}
		writeError(w, http.StatusBadRequest, "expected a multipart/form-data body")
		return
	}
	files := r.MultipartForm.File["avatar"]
	if len(files) != 1 {
		writeError(w, http.StatusBadRequest, "expected one file in the avatar field")
		return
	}
	file, err := files[0].Open()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to read avatar")
		return
	}
	defer file.Close()

	user, err := h.service.UploadAvatar(r.Context(), id, file, files[0].Size)
	switch {
	case errors.Is(err, services.ErrUserNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, services.ErrAvatarTooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, err.Error())
	case errors.Is(err, services.ErrInvalidAvatar):
		writeError(w, http.StatusUnsupportedMediaType, err.Error())
	case errors.Is(err, services.ErrAvatarStorageUnavailable):
		writeError(w, http.StatusServiceUnavailable, err.Error())
	case err != nil:
		if h.logger != nil {
			h.logger.LogError("UPLOAD_AVATAR", err)
		}
		writeError(w, http.StatusInternalServerError, "failed to upload avatar")
	default:
		if h.logger != nil {
			go h.logger.Log("UPLOAD_AVATAR", user)
		}
		writeJSON(w, http.StatusOK, user)
	}
}
