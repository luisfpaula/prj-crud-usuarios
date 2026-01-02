package api

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
)

type id uuid.UUID

type user struct {
	Id        string `json:"id,omitempty"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Biography string `json:"biography"`
}

type Application struct {
	data map[id]user
}

type Response struct {
	Error string `json:"error,omitempty"`
	Data  any    `json:"data,omitempty"`
}

func NewHandler(db Application) http.Handler {
	r := chi.NewMux()

	r.Use(middleware.Recoverer)
	r.Use(middleware.RequestID)
	r.Use(middleware.Logger)

	r.Group(func(r chi.Router) {
		r.Get("/api/users", FindAllUsers(&db))
		r.Get("/api/users/{id}", FindUserById(&db))
		r.Post("/api/users", InsertUser(&db))
		r.Put("/api/users/{id}", UpdateUser(&db))
		r.Delete("/api/users/{id}", DeleteUser(&db))
	})

	return r
}

// Retorna a lista completa de usuários.
func FindAllUsers(db *Application) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {

		if len(db.data) == 0 {
			sendJson(w, Response{Error: "internal server error"}, http.StatusInternalServerError)
			return
		}
		users := make([]user, 0, len(db.data))

		for _, value := range db.data {
			users = append(users, value)
		}

		sendJson(w, Response{Data: users}, http.StatusOK)
	}
}

// Retorna o usuário correspondente ao id ou nil se não existir.
func FindUserById(db *Application) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {

		idStr := chi.URLParam(r, "id")

		idUser, err := uuid.Parse(idStr)

		if err != nil {
			sendJson(w, Response{Error: "Falha no Parse do ID do usuário informado"}, http.StatusInternalServerError)
			return
		}

		user, ok := db.data[id(idUser)]

		if !ok {
			sendJson(w, Response{Error: "Usuário não encontrado"}, http.StatusNotFound)
			return
		}

		sendJson(w, Response{Data: user}, http.StatusOK)
	}
}

// Adiciona um novo usuário e retorna o usuário recém-criado com seu id.
func InsertUser(db *Application) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 10000)
		data, err := io.ReadAll(r.Body)

		if err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				sendJson(w, Response{Error: "body too large"}, http.StatusRequestEntityTooLarge)
				return
			}

			slog.Error("Falha ao ler o JSON do usuário", "error", err)
			sendJson(w, Response{Error: "something went wrong"}, http.StatusInternalServerError)
			return
		}

		var user user

		if err := json.Unmarshal(data, &user); err != nil {
			sendJson(w, Response{Error: "invalid body"}, http.StatusUnprocessableEntity)
			return
		}

		if user.FirstName == "" || user.LastName == "" || user.Biography == "" {
			sendJson(w, Response{Error: "missing required fields"}, http.StatusBadRequest)
			return
		}

		newId, err := uuid.NewRandom()

		if err != nil {
			sendJson(w, Response{Error: "internal server error"}, http.StatusInternalServerError)
			return
		}
		user.Id = newId.String()
		db.data[id(newId)] = user

		sendJson(w, Response{Data: user}, http.StatusCreated)
	}
}

// Atualiza o usuário existente no BD
func UpdateUser(db *Application) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		idStr := chi.URLParam(r, "id")
		idUser, err := uuid.Parse(idStr)

		if err != nil {
			sendJson(w, Response{Error: "Falha no Parse do ID do usuário informado"}, http.StatusInternalServerError)
			return
		}

		userDB, ok := db.data[id(idUser)]

		if !ok {
			sendJson(w, Response{Error: "Usuário não encontrado"}, http.StatusNotFound)
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, 10000)
		data, err := io.ReadAll(r.Body)

		if err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				sendJson(w, Response{Error: "body too large"}, http.StatusRequestEntityTooLarge)
				return
			}

			slog.Error("Falha ao ler o JSON do usuário", "error", err)
			sendJson(w, Response{Error: "something went wrong"}, http.StatusInternalServerError)
			return
		}

		var userReq user

		if err := json.Unmarshal(data, &userReq); err != nil {
			sendJson(w, Response{Error: "invalid body"}, http.StatusUnprocessableEntity)
			return
		}

		if userReq.FirstName == "" || userReq.LastName == "" || userReq.Biography == "" {
			sendJson(w, Response{Error: "missing required fields"}, http.StatusBadRequest)
			return
		}

		db.data[id(idUser)] = userReq
		userDB = db.data[id(idUser)]

		sendJson(w, Response{Data: userDB}, http.StatusOK)
	}
}

// Deleta usuário do BD
func DeleteUser(db *Application) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		idStr := chi.URLParam(r, "id")
		idUser, err := uuid.Parse(idStr)

		if err != nil {
			sendJson(w, Response{Error: "Falha no Parse do ID do usuário informado"}, http.StatusInternalServerError)
			return
		}

		_, ok := db.data[id(idUser)]

		if !ok {
			sendJson(w, Response{Error: "Usuário não encontrado"}, http.StatusNotFound)
			return
		}

		delete(db.data, id(idUser))

		sendJson(w, Response{Data: map[string]any{
			"message": "Usuário eliminado com sucesso",
		}}, http.StatusOK)
	}
}

func NewDbApp() *Application {
	return &Application{
		data: make(map[id]user),
	}
}

func sendJson(w http.ResponseWriter, resp Response, status int) {
	w.Header().Set("Content-Type", "application/json")
	data, err := json.Marshal(resp)

	if err != nil {
		slog.Error("Erro ao fazer marshal de json:", "error", err)

		sendJson(w, Response{Error: "something went wrong"}, http.StatusInternalServerError)
		return
	}

	w.WriteHeader(status)
	if _, err := w.Write(data); err != nil {
		slog.Error("Erro ao enviar a resposta", "error", err)
		return
	}

}
