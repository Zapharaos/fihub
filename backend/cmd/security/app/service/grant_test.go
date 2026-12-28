package service

import (
	"context"
	"testing"

	"github.com/Zapharaos/fihub-backend/cmd/security/app/repositories"
	"github.com/Zapharaos/fihub-backend/gen/go/securitypb"
	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/Zapharaos/fihub-backend/internal/security"
	"github.com/Zapharaos/fihub-backend/test/mocks"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// ownedPermission is a repository whose permissions the caller has
func ownedPermission(ctrl *gomock.Controller) repositories.PermissionRepository {
	pr := mocks.NewSecurityPermissionRepository(ctrl)
	pr.EXPECT().Get(gomock.Any()).Return(models.Permission{Value: "value"}, true, nil)
	return pr
}

// A caller allowed to edit the roles cannot give, to itself or to others, a right it does not have
func TestGrant_NoEscalation(t *testing.T) {
	ctx := context.Background()
	roleID, userID := uuid.New(), uuid.New()
	wildcard := models.Permission{Id: uuid.New(), Value: "*", Scope: models.AdminScope}

	setup := func(t *testing.T) (*mocks.SecurityRoleRepository, *mocks.SecurityPermissionRepository) {
		ctrl := gomock.NewController(t)
		client := mocks.NewMockPublicSecurityServiceClient(ctrl)
		client.EXPECT().CheckPermission(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, req *securitypb.CheckPermissionRequest, _ ...grpc.CallOption) (*securitypb.CheckPermissionResponse, error) {
				return &securitypb.CheckPermissionResponse{HasPermission: req.GetPermission() != "*"}, nil
			}).AnyTimes()
		security.ReplaceGlobals(security.NewPublicSecurityFacadeWithGrpcClient(client))
		rr, pr := mocks.NewSecurityRoleRepository(ctrl), mocks.NewSecurityPermissionRepository(ctrl)
		pr.EXPECT().Get(wildcard.Id).Return(wildcard, true, nil).AnyTimes()
		repositories.ReplaceGlobals(repositories.NewRepository(rr, pr))
		return rr, pr
	}
	refused := func(t *testing.T, err error) {
		t.Helper()
		assert.Equal(t, codes.FailedPrecondition, status.Code(err))
		assert.Equal(t, ErrPermissionNotGrantable.Error(), status.Convert(err).Message())
	}
	s := &Service{}
	ids := []string{wildcard.Id.String()}

	t.Run("create a role", func(t *testing.T) {
		setup(t)
		_, err := s.CreateRole(ctx, &securitypb.CreateRoleRequest{Name: "name", Permissions: ids})
		refused(t, err)
	})
	t.Run("update a role", func(t *testing.T) {
		rr, _ := setup(t)
		rr.EXPECT().ListPermissionsByRoleId(roleID).Return(nil, nil).Times(2)
		_, err := s.UpdateRole(ctx, &securitypb.UpdateRoleRequest{Id: roleID.String(), Name: "name", Permissions: ids})
		refused(t, err)
		_, err = s.SetRolePermissions(ctx, &securitypb.SetRolePermissionsRequest{Id: roleID.String(), Permissions: ids})
		refused(t, err)
	})
	t.Run("give a role", func(t *testing.T) {
		rr, _ := setup(t)
		rr.EXPECT().ListPermissionsByRoleId(roleID).Return(models.Permissions{wildcard}, nil).Times(2)
		rr.EXPECT().ListByUserId(userID).Return(nil, nil)
		_, err := s.AddUsersToRole(ctx, &securitypb.AddUsersToRoleRequest{RoleId: roleID.String(), UserIds: []string{userID.String()}})
		refused(t, err)
		_, err = s.SetRolesForUser(ctx, &securitypb.SetRolesForUserRequest{UserId: userID.String(), RoleIds: []string{roleID.String()}})
		refused(t, err)
	})
	t.Run("change the value of a permission", func(t *testing.T) {
		_, pr := setup(t)
		id := uuid.New()
		pr.EXPECT().Get(id).Return(models.Permission{Id: id, Value: "a"}, true, nil)
		_, err := s.UpdatePermission(ctx, &securitypb.UpdatePermissionRequest{Id: id.String(), Value: "*", Scope: "admin", Description: "d"})
		refused(t, err)
	})
	t.Run("remove or change what it does not have", func(t *testing.T) {
		rr, _ := setup(t)
		rr.EXPECT().ListPermissionsByRoleId(roleID).Return(models.Permissions{wildcard}, nil).Times(5)
		rr.EXPECT().ListByUserId(userID).Return(models.Roles{{Id: roleID}}, nil)
		role, user := roleID.String(), userID.String()
		_, err := s.UpdateRole(ctx, &securitypb.UpdateRoleRequest{Id: role, Name: "renamed", Permissions: ids})
		refused(t, err)
		_, err = s.SetRolePermissions(ctx, &securitypb.SetRolePermissionsRequest{Id: role})
		refused(t, err)
		_, err = s.DeleteRole(ctx, &securitypb.DeleteRoleRequest{Id: role})
		refused(t, err)
		_, err = s.RemoveUsersFromRole(ctx, &securitypb.RemoveUsersFromRoleRequest{RoleId: role, UserIds: []string{user}})
		refused(t, err)
		_, err = s.SetRolesForUser(ctx, &securitypb.SetRolesForUserRequest{UserId: user})
		refused(t, err)
		_, err = s.DeletePermission(ctx, &securitypb.DeletePermissionRequest{Id: wildcard.Id.String()})
		refused(t, err)
		_, err = s.UpdatePermission(ctx, &securitypb.UpdatePermissionRequest{Id: wildcard.Id.String(), Value: "a", Scope: "admin", Description: "d"})
		refused(t, err)
	})
	t.Run("a role left alone does not block the other changes", func(t *testing.T) {
		rr, _ := setup(t)
		rr.EXPECT().ListByUserId(userID).Return(models.Roles{{Id: roleID}}, nil)
		rr.EXPECT().SetForUser(userID, gomock.Any()).Return(nil)
		rr.EXPECT().ListWithPermissionsByUserId(userID).Return(models.RolesWithPermissions{}, nil)
		_, err := s.SetRolesForUser(ctx, &securitypb.SetRolesForUserRequest{UserId: userID.String(), RoleIds: []string{roleID.String()}})
		assert.NoError(t, err)
	})
}

// Renaming a role without the right to change its permissions must not remove them
func TestUpdateRole_KeepsPermissions(t *testing.T) {
	ctrl := gomock.NewController(t)
	client := mocks.NewMockPublicSecurityServiceClient(ctrl)
	gomock.InOrder(
		client.EXPECT().CheckPermission(gomock.Any(), gomock.Any(), gomock.Any()).Return(&securitypb.CheckPermissionResponse{HasPermission: true}, nil),
		client.EXPECT().CheckPermission(gomock.Any(), gomock.Any(), gomock.Any()).Return(&securitypb.CheckPermissionResponse{}, nil),
		client.EXPECT().CheckPermission(gomock.Any(), gomock.Any(), gomock.Any()).Return(&securitypb.CheckPermissionResponse{HasPermission: true}, nil),
	)
	security.ReplaceGlobals(security.NewPublicSecurityFacadeWithGrpcClient(client))
	roleID, permissionID := uuid.New(), uuid.New()
	rr := mocks.NewSecurityRoleRepository(ctrl)
	rr.EXPECT().ListPermissionsByRoleId(roleID).Return(models.Permissions{{Id: permissionID}}, nil)
	rr.EXPECT().Update(gomock.Any(), models.RolePermissionsInput{permissionID}).Return(nil)
	rr.EXPECT().GetWithPermissions(roleID).Return(models.RoleWithPermissions{}, true, nil)
	repositories.ReplaceGlobals(repositories.NewRepository(rr, nil))

	_, err := (&Service{}).UpdateRole(context.Background(), &securitypb.UpdateRoleRequest{Id: roleID.String(), Name: "renamed"})
	assert.NoError(t, err)
}
