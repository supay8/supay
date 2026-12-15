package http

import (
	"net/http"

	"github.com/brandsrx/supay/internal/usecase"
)

func NewPersonalSandboxHandler(uc *usecase.CompanyUsecase, provider string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := UserIDFromContext(r.Context())
		if !ok {
			WriteErrorBody(w, http.StatusUnauthorized, CodeUnauthorized, "sesión no válida")
			return
		}
		sandbox, err := uc.GetOrCreatePersonalSandbox(r.Context(), provider, userID)
		if err != nil {
			RespondError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, sandbox)
	}
}
