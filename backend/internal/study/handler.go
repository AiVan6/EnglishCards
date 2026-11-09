package study

import (
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"englishcards/internal/auth"
	"englishcards/internal/httpx"
)

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

type Handler struct {
	Svc *Service
}

func (h *Handler) Register(mux *http.ServeMux, wrap func(http.Handler) http.Handler) {
	mux.Handle("GET /api/study/next", wrap(http.HandlerFunc(h.next)))
	mux.Handle("POST /api/study/answer", wrap(http.HandlerFunc(h.answer)))
}

func (h *Handler) next(w http.ResponseWriter, r *http.Request) {
	exclude, _ := strconv.ParseInt(r.URL.Query().Get("exclude"), 10, 64)
	res, err := h.Svc.Next(r.Context(), auth.UserID(r.Context()), exclude, time.Now())
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, res)
}

// answer saves the answer and returns the next card in the same response.
func (h *Handler) answer(w http.ResponseWriter, r *http.Request) {
	var in AnswerInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	if in.WordID <= 0 || (in.Mode != "ru_en" && in.Mode != "en_ru") || !uuidRe.MatchString(in.AnswerID) {
		httpx.Error(w, http.StatusBadRequest, "Некорректный ответ")
		return
	}

	userID := auth.UserID(r.Context())
	now := time.Now()
	if err := h.Svc.Answer(r.Context(), userID, in, now); err != nil {
		if errors.Is(err, ErrWordNotFound) {
			httpx.Error(w, http.StatusNotFound, "Слово не найдено")
			return
		}
		httpx.Internal(w, err)
		return
	}
	res, err := h.Svc.Next(r.Context(), userID, in.WordID, now)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, res)
}
