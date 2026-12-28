package service

import (
	"context"
	"errors"
	"slices"

	"github.com/Zapharaos/fihub-backend/cmd/security/app/repositories"
	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/Zapharaos/fihub-backend/internal/security"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// ErrPermissionNotGrantable is returned to a caller giving, to itself or to others, a right it does not have
var ErrPermissionNotGrantable = errors.New("permission-not-grantable")

// requireOwned checks that the caller has a permission it is about to grant.
// A wildcard is only covered by the same or a wider one: "admin.*" does not match "*".
func requireOwned(ctx context.Context, value string) error {
	err := security.Facade().CheckPermission(ctx, value)
	if status.Code(err) == codes.PermissionDenied {
		zap.L().Warn("Refused to grant a permission the caller does not have", zap.String("permission", value))
		return status.Error(codes.FailedPrecondition, ErrPermissionNotGrantable.Error())
	}
	return err
}

// requireGrantablePermissions checks the permissions added to a role. Those it already has (current) are not checked:
// an administrator may edit a role holding more rights than its own.
func requireGrantablePermissions(ctx context.Context, wanted []uuid.UUID, current models.Permissions) error {
	owned := current.GetUUIDs()
	for _, id := range wanted {
		if slices.Contains(owned, id) {
			continue
		}
		permission, found, err := repositories.R().P().Get(id)
		if err != nil {
			zap.L().Error("Cannot load permission", zap.String("uuid", id.String()), zap.Error(err))
			return status.Error(codes.Internal, err.Error())
		}
		if !found {
			return status.Error(codes.InvalidArgument, "Invalid permission ID")
		}
		if err = requireOwned(ctx, permission.Value); err != nil {
			return err
		}
	}
	return nil
}

// requireGrantableRole checks every permission of a role given to a user
func requireGrantableRole(ctx context.Context, roleID uuid.UUID) error {
	permissions, err := rolePermissions(roleID)
	if err != nil {
		return err
	}
	for _, permission := range permissions {
		if err = requireOwned(ctx, permission.Value); err != nil {
			return err
		}
	}
	return nil
}

func rolePermissions(roleID uuid.UUID) (models.Permissions, error) {
	permissions, err := repositories.R().R().ListPermissionsByRoleId(roleID)
	if err != nil {
		zap.L().Error("Cannot list role permissions", zap.String("uuid", roleID.String()), zap.Error(err))
		return nil, status.Error(codes.Internal, err.Error())
	}
	return permissions, nil
}
