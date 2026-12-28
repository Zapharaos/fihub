package handlers

import (
	"encoding/json"
	"errors"
	"github.com/Zapharaos/fihub-backend/cmd/api/app/audit"
	"github.com/Zapharaos/fihub-backend/cmd/api/app/clients"
	"github.com/Zapharaos/fihub-backend/cmd/api/app/handlers/render"
	"github.com/Zapharaos/fihub-backend/gen/go/authpb"
	"github.com/Zapharaos/fihub-backend/gen/go/userpb"
	"github.com/Zapharaos/fihub-backend/internal/mappers"
	"github.com/Zapharaos/fihub-backend/internal/models"
	"go.uber.org/zap"
	"net/http"
)

// GetUser godoc
//
//	@Id				GetUser
//
//	@Summary		Get a user by ID
//	@Description	Get a user by ID. (Permission: <b>admin.users.read</b>)
//	@Tags			User
//	@Produce		json
//	@Param			id	path	string	true	"user ID"
//	@Security		Bearer
//	@Success		200	{object}	models.User				"user"
//	@Failure		400	{object}	render.ErrorResponse	"Bad PasswordRequest"
//	@Failure		401	{string}	string					"Permission denied"
//	@Failure		404	{string}	string					"User not found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/{id} [get]
func GetUser(w http.ResponseWriter, r *http.Request) {
	userId, ok := U().ParseParamUUID(w, r, "id")
	if !ok {
		return
	}

	// Get user
	userResponse, err := clients.C().User().GetUser(r.Context(), &userpb.GetUserRequest{
		Id: userId.String(),
	})
	if err != nil {
		zap.L().Error("Get user", zap.Error(err))
		render.ErrorCodesCodeToHttpCode(w, r, err)
		return
	}

	// Map the response to the models.User struct
	render.JSON(w, r, mappers.UserFromProto(userResponse.User))
}

// SetUserBlocked godoc
//
//	@Id				SetUserBlocked
//
//	@Summary		Block or unblock a user
//	@Description	A blocked user keeps the account and its data, but cannot log in: the sessions are closed and the
//	@Description	personal access tokens stop working until the user is unblocked. (Permission: <b>admin.users.update</b>)
//	@Tags			User
//	@Accept			json
//	@Param			id		path	string					true	"user ID"
//	@Param			input	body	models.UserBlockedInput	true	"blocked or not"
//	@Security		Bearer
//	@Success		200	{string}	string					"status OK"
//	@Failure		400	{object}	render.ErrorResponse	"block-self, user-more-powerful"
//	@Failure		401	{string}	string					"Permission denied"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/{id}/blocked [put]
func SetUserBlocked(w http.ResponseWriter, r *http.Request) {
	userID, ok := U().ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	var input models.UserBlockedInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil || input.Blocked == nil {
		render.BadRequest(w, r, errors.New("blocked-required"))
		return
	}
	audit.Annotate(r, "blocked", *input.Blocked)

	_, err := clients.C().User().SetUserBlocked(r.Context(), &userpb.SetUserBlockedRequest{Id: userID.String(), Blocked: *input.Blocked})
	if err == nil && *input.Blocked {
		// Already refused while blocked: closed for good, so that unblocking does not bring them back
		_, err = clients.C().Auth().RevokeOtherSessions(r.Context(), &authpb.RevokeOtherSessionsRequest{UserId: userID.String()})
	}
	if err != nil {
		zap.L().Error("Set user blocked", zap.Error(err))
		render.ErrorCodesCodeToHttpCode(w, r, err)
		return
	}
	render.OK(w, r)
}

// DeleteUser godoc
//
//	@Id				DeleteUser
//
//	@Summary		Delete a user by ID
//	@Description	Delete a user by ID. (Permission: <b>admin.users.delete</b>)
//	@Tags			User
//	@Param			id	path	string	true	"user ID"
//	@Security		Bearer
//	@Success		200	{string}	string					"status OK"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Permission denied"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/{id} [delete]
func DeleteUser(w http.ResponseWriter, r *http.Request) {
	userId, ok := U().ParseParamUUID(w, r, "id")
	if !ok {
		return
	}

	_, err := clients.C().User().DeleteUser(r.Context(), &userpb.DeleteUserRequest{
		Id: userId.String(),
	})
	if err != nil {
		zap.L().Error("Delete user", zap.Error(err))
		render.ErrorCodesCodeToHttpCode(w, r, err)
		return
	}

	render.OK(w, r)
}

// GetUserSelf godoc
//
//	@Id				GetUserSelf
//
//	@Summary		Get the currently authenticated user
//	@Description	Retrieves the currently authenticated user.
//	@Tags			User
//	@Produce		json
//	@Security		Bearer
//	@Success		200	{object}	models.User				"user"
//	@Failure		400	{string}	string					"Bad PasswordRequest"
//	@Failure		401	{string}	string					"Permission denied"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/me [get]
func GetUserSelf(w http.ResponseWriter, r *http.Request) {
	userID, found := U().GetUserIDFromContext(r)
	if !found {
		zap.L().Debug("No context user provided")
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	// Call gRPC to get user
	response, err := clients.C().User().GetUser(r.Context(), &userpb.GetUserRequest{
		Id: userID,
	})
	if err != nil {
		zap.L().Error("Get user", zap.Error(err))
		render.ErrorCodesCodeToHttpCode(w, r, err)
		return
	}

	render.JSON(w, r, mappers.UserFromProto(response.GetUser()))
}

// UpdateUserSelf godoc
//
//	@Id				UpdateUserSelf
//
//	@Summary		Update the currently authenticated user
//	@Description	Updates the first and last name of the currently authenticated user.
//	@Description	The email is ignored: it changes through the verified flow of /user/me/email.
//	@Tags			User
//	@Accept			json
//	@Produce		json
//	@Param			user	body	models.User	true	"user (json)"
//	@Security		Bearer
//	@Success		200	{object}	models.User				"user"
//	@Failure		400	{object}	render.ErrorResponse	"Bad PasswordRequest"
//	@Failure		401	{string}	string					"Permission denied"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/me [put]
func UpdateUserSelf(w http.ResponseWriter, r *http.Request) {
	userID, found := U().GetUserIDFromContext(r)
	if !found {
		zap.L().Debug("No context user provided")
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	// Parse request body
	var user models.User
	err := json.NewDecoder(r.Body).Decode(&user)
	if err != nil {
		zap.L().Warn("User json decode", zap.Error(err))
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	// The email is kept: changing it requires the verified flow (/user/me/email)
	current, err := clients.C().User().GetUser(r.Context(), &userpb.GetUserRequest{Id: userID})
	if err != nil {
		zap.L().Error("Get user", zap.Error(err))
		render.ErrorCodesCodeToHttpCode(w, r, err)
		return
	}

	// Map User to gRPC UpdateUserRequest
	updateUserRequest := &userpb.UpdateUserRequest{
		Id:        userID,
		Email:     current.GetUser().GetEmail(),
		FirstName: user.FirstName,
		LastName:  user.LastName,
	}

	// Update user
	updateUserResponse, err := clients.C().User().UpdateUser(r.Context(), updateUserRequest)
	if err != nil {
		zap.L().Error("Update user", zap.Error(err))
		render.ErrorCodesCodeToHttpCode(w, r, err)
		return
	}

	// Map the response to the models.User struct
	render.JSON(w, r, mappers.UserFromProto(updateUserResponse.User))
}

// DeleteUserSelf godoc
//
//	@Id				DeleteUserSelf
//
//	@Summary		Delete the currently authenticated user
//	@Description	Deletes the currently authenticated user.
//	@Tags			User
//	@Security		Bearer
//	@Success		200	{string}	string					"status OK"
//	@Failure		401	{string}	string					"Permission denied"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/me [delete]
func DeleteUserSelf(w http.ResponseWriter, r *http.Request) {
	userID, found := U().GetUserIDFromContext(r)
	if !found {
		zap.L().Debug("No context user provided")
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	// Delete user
	_, err := clients.C().User().DeleteUser(r.Context(), &userpb.DeleteUserRequest{
		Id: userID,
	})
	if err != nil {
		zap.L().Error("Delete user", zap.Error(err))
		render.ErrorCodesCodeToHttpCode(w, r, err)
		return
	}

	render.OK(w, r)
}
