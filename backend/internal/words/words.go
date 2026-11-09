package words

import (
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"englishcards/internal/auth"
	"englishcards/internal/httpx"
)

type Word struct {
	ID            int64      `json:"id"`
	English       string     `json:"english"`
	Translation   string     `json:"translation"`
	Transcription string     `json:"transcription"`
	Included      bool       `json:"included"`
	Status        string     `json:"status"` // new | learning | learned
	DueAt         *time.Time `json:"due_at"`
	CreatedAt     time.Time  `json:"created_at"`
}

type Input struct {
	English       string `json:"english"`
	Translation   string `json:"translation"`
	Transcription string `json:"transcription"`
}

func (in *Input) normalize() string {
	in.English = strings.Join(strings.Fields(in.English), " ")
	in.Translation = strings.Join(strings.Fields(in.Translation), " ")
	in.Transcription = strings.TrimSpace(in.Transcription)
	switch {
	case in.English == "":
		return "Введите английское слово"
	case in.Translation == "":
		return "Введите перевод"
	case utf8.RuneCountInString(in.English) > 100:
		return "Слово слишком длинное (до 100 символов)"
	case utf8.RuneCountInString(in.Translation) > 200:
		return "Перевод слишком длинный (до 200 символов)"
	case utf8.RuneCountInString(in.Transcription) > 100:
		return "Транскрипция слишком длинная (до 100 символов)"
	}
	return ""
}

type Handler struct {
	Pool *pgxpool.Pool
}

func (h *Handler) Register(mux *http.ServeMux, wrap func(http.Handler) http.Handler) {
	mux.Handle("GET /api/words", wrap(http.HandlerFunc(h.list)))
	mux.Handle("POST /api/words", wrap(http.HandlerFunc(h.create)))
	mux.Handle("PUT /api/words/{id}", wrap(http.HandlerFunc(h.update)))
	mux.Handle("DELETE /api/words/{id}", wrap(http.HandlerFunc(h.delete)))
	mux.Handle("PUT /api/words/included", wrap(http.HandlerFunc(h.setIncluded)))
}

const selectCols = `id, english, translation, transcription, included,
	CASE WHEN learned_at IS NOT NULL THEN 'learned'
	     WHEN introduced_at IS NOT NULL THEN 'learning'
	     ELSE 'new' END,
	due_at, created_at`

func scanWord(row pgx.Row) (Word, error) {
	var w Word
	err := row.Scan(&w.ID, &w.English, &w.Translation, &w.Transcription, &w.Included, &w.Status, &w.DueAt, &w.CreatedAt)
	return w, err
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	rows, err := h.Pool.Query(r.Context(),
		`SELECT `+selectCols+` FROM words WHERE user_id=$1 ORDER BY created_at DESC, id DESC`,
		auth.UserID(r.Context()))
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	defer rows.Close()
	list := []Word{}
	for rows.Next() {
		word, err := scanWord(rows)
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		list = append(list, word)
	}
	if err := rows.Err(); err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, list)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in Input
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	if msg := in.normalize(); msg != "" {
		httpx.Error(w, http.StatusBadRequest, msg)
		return
	}
	word, err := scanWord(h.Pool.QueryRow(r.Context(), `
		INSERT INTO words (user_id, english, translation, transcription)
		VALUES ($1, $2, $3, $4) RETURNING `+selectCols,
		auth.UserID(r.Context()), in.English, in.Translation, in.Transcription))
	if writeErr(w, err) {
		return
	}
	httpx.JSON(w, http.StatusCreated, word)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(r)
	if !ok {
		httpx.Error(w, http.StatusNotFound, "Слово не найдено")
		return
	}
	var in Input
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	if msg := in.normalize(); msg != "" {
		httpx.Error(w, http.StatusBadRequest, msg)
		return
	}
	word, err := scanWord(h.Pool.QueryRow(r.Context(), `
		UPDATE words SET english=$3, translation=$4, transcription=$5, updated_at=now()
		WHERE id=$1 AND user_id=$2 RETURNING `+selectCols,
		id, auth.UserID(r.Context()), in.English, in.Translation, in.Transcription))
	if writeErr(w, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, word)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(r)
	if !ok {
		httpx.Error(w, http.StatusNotFound, "Слово не найдено")
		return
	}
	tag, err := h.Pool.Exec(r.Context(), `DELETE FROM words WHERE id=$1 AND user_id=$2`, id, auth.UserID(r.Context()))
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, "Слово не найдено")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// setIncluded includes/excludes words from study. Either ids or all=true.
func (h *Handler) setIncluded(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IDs      []int64 `json:"ids"`
		All      bool    `json:"all"`
		Included bool    `json:"included"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	if !in.All && len(in.IDs) == 0 {
		httpx.Error(w, http.StatusBadRequest, "Не выбраны слова")
		return
	}
	userID := auth.UserID(r.Context())
	var err error
	if in.All {
		_, err = h.Pool.Exec(r.Context(), `UPDATE words SET included=$2, updated_at=now() WHERE user_id=$1`, userID, in.Included)
	} else {
		_, err = h.Pool.Exec(r.Context(),
			`UPDATE words SET included=$3, updated_at=now() WHERE user_id=$1 AND id = ANY($2)`,
			userID, in.IDs, in.Included)
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// writeErr maps DB errors to responses; returns true if a response was written.
func writeErr(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, http.StatusNotFound, "Слово не найдено")
		return true
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		httpx.Error(w, http.StatusConflict, "Такое слово с этим переводом уже есть в словаре")
		return true
	}
	httpx.Internal(w, err)
	return true
}
