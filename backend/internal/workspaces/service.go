package workspaces

import (
	"context"
	"fmt"
	"log/slog"
	"net/mail"
	"strings"
	"time"

	"github.com/stonith404/umpteenth/backend/internal/apperror"
	"github.com/stonith404/umpteenth/backend/internal/database"
	"github.com/stonith404/umpteenth/backend/internal/principal"
	"github.com/stonith404/umpteenth/backend/internal/utils/crypto"
	"github.com/stonith404/umpteenth/backend/internal/workspaces/workspacesdb"
)

// InvitePath is the page that asks someone whether to accept an invite, followed by the token of an invite link or the ID of an email invite
const InvitePath = "/invite/"

// maxNameLength bounds workspace names, which the API also checks on input
const maxNameLength = 100

// errDisabled answers everything that needs several workspaces while they are turned off
func errDisabled() error {
	return apperror.Forbidden("Workspaces are turned off on this instance")
}

// LoginInfo is who just signed in
type LoginInfo struct {
	UserID string
	// Redirect is where the login returns to, which is the invite page when the login started from an invite link
	Redirect string
}

// ResolveLogin picks the workspace a sign-in lands in and returns where the browser goes next
// With workspaces turned on a user without any workspace gets a personal one, and an invite waiting for their email address opens the invite page
// Nobody joins a workspace without confirming it there, since anyone can invite any address or start a sign-in with an invite link in someone's browser, and people would enter their keys into a workspace that isn't theirs
func (m *Module) ResolveLogin(ctx context.Context, info LoginInfo) (workspaceID, redirect string, err error) {
	redirect = info.Redirect

	// With workspaces turned off everyone joins the default workspace, which its first member owns
	if !m.enabled {
		err = m.db.InTx(ctx, func(tx *database.Tx) error {
			return joinDefault(ctx, workspacesdb.New(tx), info.UserID)
		})
		if err != nil {
			return "", "", fmt.Errorf("failed to join the default workspace: %w", err)
		}
		return DefaultID, redirect, nil
	}

	var created string
	err = m.db.InTx(ctx, func(tx *database.Tx) error {
		q := workspacesdb.New(tx)

		// Concurrent sign-ins of the same user take turns, so they can't both create a personal workspace
		err := q.LockUser(ctx, info.UserID)
		if err != nil {
			return err
		}
		workspaceID, created, err = landing(ctx, q, info.UserID)
		if err != nil || strings.HasPrefix(redirect, InvitePath) {
			return err
		}

		invite, err := q.NextEmailInvite(ctx, workspacesdb.NextEmailInviteParams{UserID: info.UserID, Now: database.Now()})
		if err == nil {
			redirect = InvitePath + invite
		} else if !database.IsNotFound(err) {
			return err
		}
		return nil
	})
	if err != nil {
		return "", "", fmt.Errorf("failed to pick the workspace to sign in to: %w", err)
	}

	m.seedWorkspace(ctx, created)
	return workspaceID, redirect, nil
}

// relocate picks a new workspace for a session whose workspace the user just left or deleted
func (m *Module) relocate(ctx context.Context, userID string) (string, error) {
	var workspaceID, created string
	err := m.db.InTx(ctx, func(tx *database.Tx) error {
		q := workspacesdb.New(tx)
		err := q.LockUser(ctx, userID)
		if err != nil {
			return err
		}
		workspaceID, created, err = landing(ctx, q, userID)
		return err
	})
	if err != nil {
		return "", fmt.Errorf("failed to pick the next workspace: %w", err)
	}

	m.seedWorkspace(ctx, created)
	return workspaceID, nil
}

// joinDefault makes the user a member of the default workspace, as its owner if it has none yet
func joinDefault(ctx context.Context, q *workspacesdb.Queries, userID string) error {
	now := database.Now()
	n, err := q.ClaimOwnerless(ctx, workspacesdb.ClaimOwnerlessParams{WorkspaceID: DefaultID, UserID: userID, CreatedAt: now})
	if err != nil {
		return err
	}
	if n == 0 {
		_, err = q.AddMember(ctx, workspacesdb.AddMemberParams{WorkspaceID: DefaultID, UserID: userID, Role: string(principal.RoleMember), CreatedAt: now})
		if err != nil {
			return err
		}
	}
	return q.SetLastWorkspace(ctx, workspacesdb.SetLastWorkspaceParams{ID: userID, WorkspaceID: new(DefaultID)})
}

// landing picks the workspace a user lands in: the one they were in last, else their oldest
// A user without any workspace claims a default workspace nobody owns yet, which is how a fresh instance gets its owner, or otherwise gets a personal workspace, whose ID it returns as created
func landing(ctx context.Context, q *workspacesdb.Queries, userID string) (workspaceID, created string, err error) {
	// Make sure the user has a workspace at all
	count, err := q.CountUserMemberships(ctx, userID)
	if err != nil {
		return "", "", err
	}
	if count == 0 {
		now := database.Now()
		n, err := q.ClaimOwnerless(ctx, workspacesdb.ClaimOwnerlessParams{WorkspaceID: DefaultID, UserID: userID, CreatedAt: now})
		if err != nil {
			return "", "", err
		}
		if n > 0 {
			workspaceID = DefaultID
		} else {
			user, err := q.GetLoginUser(ctx, userID)
			if err != nil {
				return "", "", err
			}
			created = database.NewID()
			err = q.CreateWorkspace(ctx, workspacesdb.CreateWorkspaceParams{ID: created, Name: personalName(user.Name, user.Email), CreatedAt: now})
			if err != nil {
				return "", "", err
			}
			_, err = q.AddMember(ctx, workspacesdb.AddMemberParams{WorkspaceID: created, UserID: userID, Role: string(principal.RoleOwner), CreatedAt: now})
			if err != nil {
				return "", "", err
			}
			workspaceID = created
		}
	}

	// Prefer the last workspace the user is still a member of, then the oldest
	if workspaceID == "" {
		user, err := q.GetLoginUser(ctx, userID)
		if err != nil {
			return "", "", err
		}
		if user.LastWorkspaceID != nil {
			_, err = q.GetMemberRole(ctx, workspacesdb.GetMemberRoleParams{WorkspaceID: *user.LastWorkspaceID, UserID: userID})
			if err == nil {
				workspaceID = *user.LastWorkspaceID
			} else if !database.IsNotFound(err) {
				return "", "", err
			}
		}
	}
	if workspaceID == "" {
		workspaceID, err = q.OldestMembership(ctx, userID)
		if err != nil {
			return "", "", err
		}
	}

	err = q.SetLastWorkspace(ctx, workspacesdb.SetLastWorkspaceParams{ID: userID, WorkspaceID: &workspaceID})
	return workspaceID, created, err
}

// personalName names the workspace a new user gets, after their name or else their email address
func personalName(name, email *string) string {
	owner := ""
	switch {
	case name != nil && strings.TrimSpace(*name) != "":
		owner = strings.TrimSpace(*name)
	case email != nil && *email != "":
		owner, _, _ = strings.Cut(*email, "@")
	}
	if owner == "" {
		return "Personal workspace"
	}
	suffix := "'s workspace"
	if runes := []rune(owner); len(runes)+len(suffix) > maxNameLength {
		owner = string(runes[:maxNameLength-len(suffix)])
	}
	return owner + suffix
}

// seedWorkspace runs the seeder on a new workspace after its transaction committed, since the seeder writes outside it
// A failure only costs the new workspace what the seeder adds, so it is logged instead of failing the request
func (m *Module) seedWorkspace(ctx context.Context, workspaceID string) {
	if workspaceID == "" || m.seed == nil {
		return
	}
	err := m.seed(ctx, workspaceID)
	if err != nil {
		slog.WarnContext(ctx, "Failed to seed a new workspace", slog.String("workspace", workspaceID), slog.Any("error", err))
	}
}

// Create makes a workspace owned by the user
func (m *Module) Create(ctx context.Context, userID, name string) (string, error) {
	if !m.enabled {
		return "", errDisabled()
	}

	id := database.NewID()
	err := m.db.InTx(ctx, func(tx *database.Tx) error {
		q := workspacesdb.New(tx)
		now := database.Now()
		err := q.CreateWorkspace(ctx, workspacesdb.CreateWorkspaceParams{ID: id, Name: name, CreatedAt: now})
		if err != nil {
			return err
		}
		_, err = q.AddMember(ctx, workspacesdb.AddMemberParams{WorkspaceID: id, UserID: userID, Role: string(principal.RoleOwner), CreatedAt: now})
		if err != nil {
			return err
		}
		return q.SetLastWorkspace(ctx, workspacesdb.SetLastWorkspaceParams{ID: userID, WorkspaceID: &id})
	})
	if err != nil {
		return "", fmt.Errorf("failed to create workspace: %w", err)
	}

	m.seedWorkspace(ctx, id)
	return id, nil
}

// Rename changes a workspace's name
func (m *Module) Rename(ctx context.Context, workspaceID, name string) error {
	n, err := m.queries.RenameWorkspace(ctx, workspacesdb.RenameWorkspaceParams{ID: workspaceID, Name: name})
	if err != nil {
		return fmt.Errorf("failed to rename workspace: %w", err)
	}
	if n == 0 {
		return apperror.NotFound("Workspace")
	}
	return nil
}

// Delete removes a workspace with everything in it
func (m *Module) Delete(ctx context.Context, workspaceID string) error {
	if !m.enabled {
		return errDisabled()
	}

	// Refuse while runs are active, and release what the rows don't take with them
	var after func(context.Context)
	if m.cleanup != nil {
		var err error
		after, err = m.cleanup.BeforeDelete(ctx, workspaceID)
		if err != nil {
			return err
		}
	}

	// Every tenant row goes with the workspace through its foreign key
	n, err := m.queries.DeleteWorkspace(ctx, workspaceID)
	if err != nil {
		return fmt.Errorf("failed to delete workspace: %w", err)
	}
	if n == 0 {
		return apperror.NotFound("Workspace")
	}

	// Files can take a while to delete, so they go after the response in the background
	if after != nil {
		go func() {
			cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Minute)
			defer cancel()
			after(cleanupCtx)
		}()
	}
	return nil
}

// OfferOwnership lets a member take over the workspace, which only happens once they accept
func (m *Module) OfferOwnership(ctx context.Context, workspaceID, toUserID string) error {
	role, err := m.queries.GetMemberRole(ctx, workspacesdb.GetMemberRoleParams{WorkspaceID: workspaceID, UserID: toUserID})
	if database.IsNotFound(err) {
		return apperror.NotFound("Member")
	} else if err != nil {
		return fmt.Errorf("failed to load member: %w", err)
	}
	if principal.Role(role) == principal.RoleOwner {
		return apperror.Conflict("This member owns the workspace already")
	}
	return m.queries.OfferOwnership(ctx, workspacesdb.OfferOwnershipParams{WorkspaceID: workspaceID, UserID: toUserID})
}

// AcceptOwnership makes the member the ownership was offered to the owner of the workspace, and the previous owner an admin
func (m *Module) AcceptOwnership(ctx context.Context, workspaceID, userID string) error {
	return m.db.InTx(ctx, func(tx *database.Tx) error {
		q := workspacesdb.New(tx)

		// Writing the user's row makes handovers to the same person take turns, so that each one's check of their limits counts the workspaces of the others
		err := q.LockUser(ctx, userID)
		if err != nil {
			return fmt.Errorf("failed to lock the new owner: %w", err)
		}

		// The unique owner index is checked per statement, so the current owner steps down first
		err = q.DemoteOwner(ctx, workspaceID)
		if err != nil {
			return fmt.Errorf("failed to demote the owner: %w", err)
		}

		// Without an offer nobody takes over, and the error rolls back the demotion so the workspace keeps its owner
		n, err := q.PromoteToOwner(ctx, workspacesdb.PromoteToOwnerParams{WorkspaceID: workspaceID, UserID: userID})
		if err != nil {
			return fmt.Errorf("failed to promote the new owner: %w", err)
		}
		if n == 0 {
			return apperror.Conflict("Nobody offers you the ownership of this workspace")
		}

		// Otherwise someone at their limits could pass on workspaces and start over with new ones
		if m.limits != nil {
			return m.limits.CheckHandover(ctx, tx, workspaceID)
		}
		return nil
	})
}

// errMemberChanged answers a role change or removal of a member who became the owner or left since it was checked
func errMemberChanged() error {
	return apperror.Conflict("The member changed in the meantime, reload and try again")
}

// Leave removes the user from the workspace, which the owner can only do after handing it over
func (m *Module) Leave(ctx context.Context, workspaceID, userID string) error {
	if !m.enabled {
		return errDisabled()
	}
	role, err := m.queries.GetMemberRole(ctx, workspacesdb.GetMemberRoleParams{WorkspaceID: workspaceID, UserID: userID})
	if database.IsNotFound(err) {
		return apperror.Conflict("You aren't a member of this workspace")
	} else if err != nil {
		return fmt.Errorf("failed to load membership: %w", err)
	}
	if principal.Role(role) == principal.RoleOwner {
		return apperror.Conflict("Hand over ownership before leaving the workspace")
	}
	// Losing membership or admin rights permanently revokes invitations issued under that authority
	return m.db.InTx(ctx, func(tx *database.Tx) error {
		q := workspacesdb.New(tx)
		n, err := q.RemoveMember(ctx, workspacesdb.RemoveMemberParams{WorkspaceID: workspaceID, UserID: userID})
		if err != nil {
			return fmt.Errorf("failed to leave workspace: %w", err)
		}
		if n == 0 {
			return errMemberChanged()
		}
		return q.RevokeMemberInvites(ctx, workspacesdb.RevokeMemberInvitesParams{WorkspaceID: workspaceID, UserID: &userID})
	})
}

// SetRole changes a member's role, which can't make or unmake the owner since that takes a handover
func (m *Module) SetRole(ctx context.Context, workspaceID, userID string, role principal.Role) error {
	if role != principal.RoleAdmin && role != principal.RoleMember {
		return apperror.InvalidField("role", "invalid", "must be admin or member, the owner changes by handing over ownership")
	}
	current, err := m.memberRole(ctx, workspaceID, userID)
	if err != nil {
		return err
	}
	if current == principal.RoleOwner {
		return apperror.Forbidden("The owner's role changes by handing over ownership")
	}
	// Losing membership or admin rights permanently revokes invitations issued under that authority
	return m.db.InTx(ctx, func(tx *database.Tx) error {
		q := workspacesdb.New(tx)
		n, err := q.SetMemberRole(ctx, workspacesdb.SetMemberRoleParams{WorkspaceID: workspaceID, UserID: userID, Role: string(role)})
		if err != nil {
			return fmt.Errorf("failed to change role: %w", err)
		}
		if n == 0 {
			return errMemberChanged()
		}
		if role != principal.RoleMember {
			return nil
		}
		return q.RevokeMemberInvites(ctx, workspacesdb.RevokeMemberInvitesParams{WorkspaceID: workspaceID, UserID: &userID})
	})
}

// Remove takes a member out of the workspace
// With workspaces turned off people would only rejoin at their next sign-in, so they are deactivated instead
func (m *Module) Remove(ctx context.Context, workspaceID, userID string) error {
	if !m.enabled {
		return apperror.Forbidden("Everyone who signs in joins this workspace, so deactivate the user instead")
	}
	current, err := m.memberRole(ctx, workspaceID, userID)
	if err != nil {
		return err
	}
	if current == principal.RoleOwner {
		return apperror.Forbidden("The owner can't be removed, only hand over ownership")
	}
	// Losing membership or admin rights permanently revokes invitations issued under that authority
	return m.db.InTx(ctx, func(tx *database.Tx) error {
		q := workspacesdb.New(tx)
		n, err := q.RemoveMember(ctx, workspacesdb.RemoveMemberParams{WorkspaceID: workspaceID, UserID: userID})
		if err != nil {
			return fmt.Errorf("failed to remove member: %w", err)
		}
		if n == 0 {
			return errMemberChanged()
		}
		return q.RevokeMemberInvites(ctx, workspacesdb.RevokeMemberInvitesParams{WorkspaceID: workspaceID, UserID: &userID})
	})
}

func (m *Module) memberRole(ctx context.Context, workspaceID, userID string) (principal.Role, error) {
	role, err := m.queries.GetMemberRole(ctx, workspacesdb.GetMemberRoleParams{WorkspaceID: workspaceID, UserID: userID})
	if database.IsNotFound(err) {
		return "", apperror.NotFound("Member")
	} else if err != nil {
		return "", fmt.Errorf("failed to load member: %w", err)
	}
	return principal.Role(role), nil
}

// Switch confirms the user may open the workspace and remembers it as the one to sign in to next time
func (m *Module) Switch(ctx context.Context, workspaceID, userID string) error {
	if !m.enabled && workspaceID != DefaultID {
		return errDisabled()
	}
	_, err := m.Access(ctx, workspaceID, userID)
	if apperror.IsCode(err, apperror.CodeNotSignedIn) {
		return apperror.NotFound("Workspace")
	} else if err != nil {
		return err
	}
	err = m.queries.SetLastWorkspace(ctx, workspacesdb.SetLastWorkspaceParams{ID: userID, WorkspaceID: &workspaceID})
	if err != nil {
		return fmt.Errorf("failed to remember the workspace: %w", err)
	}
	return nil
}

// InviteResult is what creating an invite produced
type InviteResult struct {
	// Token is the secret of an invite link, which is only ever shown here
	Token string
}

// Invite invites someone to the workspace, through a link when email is empty or else through their email address
func (m *Module) Invite(ctx context.Context, workspaceID, createdBy, email string, role principal.Role, ttl time.Duration) (InviteResult, error) {
	if !m.enabled {
		return InviteResult{}, errDisabled()
	}
	if role != principal.RoleAdmin && role != principal.RoleMember {
		return InviteResult{}, apperror.InvalidField("role", "invalid", "must be admin or member")
	}
	now := database.Now()
	expiresAt := now + ttl.Milliseconds()

	// A link invite is a secret only the person it is sent to knows, so only its hash is stored
	if email == "" {
		token := crypto.RandomToken(32)
		hash := crypto.HashToken(token)
		id := database.NewID()
		err := m.queries.CreateLinkInvite(ctx, workspacesdb.CreateLinkInviteParams{
			ID: id, WorkspaceID: workspaceID, Role: string(role), TokenHash: &hash, CreatedBy: &createdBy, CreatedAt: now, ExpiresAt: expiresAt,
		})
		if err != nil {
			return InviteResult{}, fmt.Errorf("failed to create invite: %w", err)
		}
		return InviteResult{Token: token}, nil
	}

	folds := FoldsIntoAnotherAddress(email)
	email = normalizeEmail(email)
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email || folds {
		return InviteResult{}, apperror.InvalidField("email", "invalid", "must be an email address")
	}
	members, err := m.queries.CountMembersWithEmail(ctx, workspacesdb.CountMembersWithEmailParams{WorkspaceID: workspaceID, Email: &email})
	if err != nil {
		return InviteResult{}, fmt.Errorf("failed to look up the invited address: %w", err)
	}
	if members > 0 {
		return InviteResult{}, apperror.Conflict("That person is already a member of this workspace")
	}

	// The invite waits for a sign-in with the address even when it belongs to someone with an account, since adding them right away would tell anyone who can make a workspace which addresses have one
	err = m.queries.UpsertEmailInvite(ctx, workspacesdb.UpsertEmailInviteParams{
		ID: database.NewID(), WorkspaceID: workspaceID, Role: string(role), Email: &email, CreatedBy: &createdBy, CreatedAt: now, ExpiresAt: expiresAt,
	})
	if err != nil {
		return InviteResult{}, fmt.Errorf("failed to create invite: %w", err)
	}
	return InviteResult{}, nil
}

// DeleteInvite revokes an invite
func (m *Module) DeleteInvite(ctx context.Context, workspaceID, inviteID string) error {
	n, err := m.queries.DeleteInvite(ctx, workspacesdb.DeleteInviteParams{WorkspaceID: workspaceID, ID: inviteID})
	if err != nil {
		return fmt.Errorf("failed to delete invite: %w", err)
	}
	if n == 0 {
		return apperror.NotFound("Invite")
	}
	return nil
}

// InvitePreview is what an invite link offers, shown before it is accepted
type InvitePreview struct {
	WorkspaceName string
	Role          principal.Role
	InvitedBy     *string
	ExpiresAt     int64
	Expired       bool
	AlreadyMember bool
	// ByEmail tells an email invite, which can be declined, from a link that may be meant for someone else
	ByEmail bool
}

// getInvite loads the invite a token stands for, which for an email invite is its ID and only works for the user it was sent to
func getInvite(ctx context.Context, q *workspacesdb.Queries, token, userID string) (workspacesdb.GetInviteRow, error) {
	hash := crypto.HashToken(token)
	inv, err := q.GetInvite(ctx, workspacesdb.GetInviteParams{TokenHash: &hash, ID: token, UserID: userID})
	if database.IsNotFound(err) {
		return workspacesdb.GetInviteRow{}, apperror.NotFound("Invite")
	} else if err != nil {
		return workspacesdb.GetInviteRow{}, fmt.Errorf("failed to load invite: %w", err)
	}
	return inv, nil
}

// LookupInvite shows what an invite offers to the user who opened it
func (m *Module) LookupInvite(ctx context.Context, token, userID string) (InvitePreview, error) {
	if !m.enabled {
		return InvitePreview{}, errDisabled()
	}
	inv, err := getInvite(ctx, m.queries, token, userID)
	if err != nil {
		return InvitePreview{}, err
	}

	_, err = m.queries.GetMemberRole(ctx, workspacesdb.GetMemberRoleParams{WorkspaceID: inv.WorkspaceID, UserID: userID})
	if err != nil && !database.IsNotFound(err) {
		return InvitePreview{}, fmt.Errorf("failed to load membership: %w", err)
	}
	invitedBy := inv.CreatedByName
	if invitedBy == nil {
		invitedBy = inv.CreatedByEmail
	}
	return InvitePreview{
		WorkspaceName: inv.WorkspaceName,
		Role:          principal.Role(inv.Role),
		InvitedBy:     invitedBy,
		ExpiresAt:     inv.ExpiresAt,
		Expired:       inv.ExpiresAt <= database.Now(),
		AlreadyMember: err == nil,
		ByEmail:       inv.Email != nil,
	}, nil
}

// CheckInvite fails unless the invite link can still be accepted, which lets someone without an account create one to accept it
func (m *Module) CheckInvite(ctx context.Context, token string) error {
	if !m.enabled {
		return errDisabled()
	}
	inv, err := getInvite(ctx, m.queries, token, "")
	if err != nil {
		return err
	}
	if inv.ExpiresAt <= database.Now() {
		return apperror.Conflict("This invite has expired, ask for a new one")
	}
	return nil
}

// AcceptInvite joins the user to the workspace of an invite and returns the workspace
// The invite is used up unless the user was a member already, so a link can still reach the person it was meant for
func (m *Module) AcceptInvite(ctx context.Context, token, userID string) (string, error) {
	if !m.enabled {
		return "", errDisabled()
	}
	var workspaceID string
	err := m.db.InTx(ctx, func(tx *database.Tx) error {
		q := workspacesdb.New(tx)
		inv, err := getInvite(ctx, q, token, userID)
		if err != nil {
			return err
		}
		now := database.Now()
		if inv.ExpiresAt <= now {
			return apperror.Conflict("This invite has expired, ask for a new one")
		}
		workspaceID = inv.WorkspaceID

		_, err = q.GetMemberRole(ctx, workspacesdb.GetMemberRoleParams{WorkspaceID: workspaceID, UserID: userID})
		if err != nil && !database.IsNotFound(err) {
			return fmt.Errorf("failed to load membership: %w", err)
		}
		if err != nil {
			// The invite is used up before anyone joins with it, and only the acceptance whose delete removed it may join, since others may have read it at the same time
			n, err := q.DeleteInvite(ctx, workspacesdb.DeleteInviteParams{WorkspaceID: workspaceID, ID: inv.ID})
			if err != nil {
				return fmt.Errorf("failed to use up invite: %w", err)
			}
			if n == 0 {
				return apperror.NotFound("Invite")
			}
			_, err = q.AddMember(ctx, workspacesdb.AddMemberParams{WorkspaceID: workspaceID, UserID: userID, Role: inv.Role, CreatedAt: now})
			if err != nil {
				return fmt.Errorf("failed to join workspace: %w", err)
			}
		}
		return q.SetLastWorkspace(ctx, workspacesdb.SetLastWorkspaceParams{ID: userID, WorkspaceID: &workspaceID})
	})
	return workspaceID, err
}

// DeclineInvite removes an invite its receiver doesn't want, which would otherwise come up again at every sign-in until it expires
func (m *Module) DeclineInvite(ctx context.Context, token, userID string) error {
	inv, err := getInvite(ctx, m.queries, token, userID)
	if err != nil {
		return err
	}
	return m.DeleteInvite(ctx, inv.WorkspaceID, inv.ID)
}

// FoldsIntoAnotherAddress reports whether lowercasing the address gives someone else's, since "İ" and the Kelvin sign are the only letters outside ASCII that become ASCII ones
func FoldsIntoAnotherAddress(email string) bool {
	return strings.ContainsAny(email, "\u0130\u212A")
}

// normalizeEmail makes addresses comparable, since providers and people differ in how they capitalize them
func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
