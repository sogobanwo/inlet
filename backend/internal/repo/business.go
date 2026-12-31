package repo

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/jes-labs/inlet/internal/entity"
	"github.com/jes-labs/inlet/internal/repo/sqlcgen"
	"github.com/jes-labs/inlet/internal/usecase"
)

func (p *Postgres) inTx(ctx context.Context, fn func(q *sqlcgen.Queries) error) error {
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(p.queries.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit()
}

// asMember runs fn while holding the business's lock, once it has checked that
// the actor is still in the business with one of these roles. Without the
// re-check, two owners could remove each other at the same moment.
func (p *Postgres) asMember(ctx context.Context, actor usecase.BusinessIdentity, roles []usecase.BusinessRole, fn func(q *sqlcgen.Queries, business, member uuid.UUID) error) error {
	business, err := uuid.Parse(actor.UserID)
	if err != nil {
		return fmt.Errorf("invalid user id %q: %w", actor.UserID, err)
	}
	member, err := uuid.Parse(actor.MemberID)
	if err != nil {
		return fmt.Errorf("invalid member id %q: %w", actor.MemberID, err)
	}
	return p.inTx(ctx, func(q *sqlcgen.Queries) error {
		if _, err := q.LockBusiness(ctx, business); err != nil {
			return err
		}
		m, err := q.BusinessMemberByID(ctx, member)
		if errors.Is(err, sql.ErrNoRows) {
			return usecase.ErrForbidden
		}
		if err != nil {
			return err
		}
		if m.UserID != business || !slices.Contains(roles, usecase.BusinessRole(m.Role)) {
			return usecase.ErrForbidden
		}
		return fn(q, business, member)
	})
}

var (
	ownersOnly = []usecase.BusinessRole{usecase.BusinessOwner}
	writers    = []usecase.BusinessRole{usecase.BusinessOwner, usecase.BusinessDeveloper}
)

func (p *Postgres) CreateBusiness(ctx context.Context, businessName, name, email, passwordHash string) (string, error) {
	var memberID uuid.UUID
	err := p.inTx(ctx, func(q *sqlcgen.Queries) error {
		userID, err := q.CreateCustomer(ctx, sqlcgen.CreateCustomerParams{Email: email, OrgName: toNull(&businessName)})
		if err != nil {
			return err
		}
		memberID, err = q.InsertBusinessMember(ctx, sqlcgen.InsertBusinessMemberParams{
			UserID: userID, Email: email, DisplayName: name, PasswordHash: passwordHash, Role: string(usecase.BusinessOwner),
		})
		return err
	})
	if isUniqueViolation(err) {
		return "", usecase.ErrDuplicateEmail
	}
	return memberID.String(), err
}

func (p *Postgres) BusinessCredentials(ctx context.Context, email string) (string, string, bool, error) {
	m, err := p.queries.BusinessMemberByEmail(ctx, email)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, err
	}
	return m.ID.String(), m.PasswordHash, true, nil
}

func (p *Postgres) CreateBusinessSession(ctx context.Context, memberID, tokenHash string, expiresAt time.Time) error {
	id, err := uuid.Parse(memberID)
	if err != nil {
		return fmt.Errorf("invalid member id %q: %w", memberID, err)
	}
	return p.inTx(ctx, func(q *sqlcgen.Queries) error {
		if err := q.DeleteExpiredBusinessSessions(ctx); err != nil {
			return err
		}
		if err := q.InsertBusinessSession(ctx, sqlcgen.InsertBusinessSessionParams{TokenHash: tokenHash, MemberID: id, ExpiresAt: expiresAt}); err != nil {
			return err
		}
		return q.TouchBusinessLogin(ctx, id)
	})
}

func (p *Postgres) BusinessSession(ctx context.Context, tokenHash string) (*usecase.BusinessIdentity, error) {
	r, err := p.queries.BusinessSessionLookup(ctx, tokenHash)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &usecase.BusinessIdentity{
		MemberID: r.ID.String(), UserID: r.UserID.String(), Email: r.Email, Name: r.DisplayName,
		Role: usecase.BusinessRole(r.Role), BusinessName: r.BusinessName,
	}, nil
}

func (p *Postgres) EndBusinessSession(ctx context.Context, tokenHash string) error {
	return p.queries.DeleteBusinessSession(ctx, tokenHash)
}

func (p *Postgres) BusinessPasswordHash(ctx context.Context, memberID string) (string, error) {
	id, err := uuid.Parse(memberID)
	if err != nil {
		return "", fmt.Errorf("invalid member id %q: %w", memberID, err)
	}
	m, err := p.queries.BusinessMemberByID(ctx, id)
	return m.PasswordHash, err
}

func (p *Postgres) SetBusinessPassword(ctx context.Context, memberID, passwordHash, keepTokenHash string) error {
	id, err := uuid.Parse(memberID)
	if err != nil {
		return fmt.Errorf("invalid member id %q: %w", memberID, err)
	}
	return p.inTx(ctx, func(q *sqlcgen.Queries) error {
		return setPassword(ctx, q, id, passwordHash, keepTokenHash)
	})
}

func setPassword(ctx context.Context, q *sqlcgen.Queries, member uuid.UUID, passwordHash, keepTokenHash string) error {
	if err := q.SetBusinessPassword(ctx, sqlcgen.SetBusinessPasswordParams{ID: member, PasswordHash: passwordHash}); err != nil {
		return err
	}
	return q.DeleteBusinessMemberSessions(ctx, sqlcgen.DeleteBusinessMemberSessionsParams{MemberID: member, Keep: keepTokenHash})
}

func (p *Postgres) BusinessTeam(ctx context.Context, userID string) (entity.BusinessTeam, error) {
	team := entity.BusinessTeam{Members: []entity.BusinessMember{}, Invites: []entity.BusinessInvite{}}
	id, err := uuid.Parse(userID)
	if err != nil {
		return team, fmt.Errorf("invalid user id %q: %w", userID, err)
	}
	members, err := p.queries.ListBusinessMembers(ctx, id)
	if err != nil {
		return team, err
	}
	for _, m := range members {
		member := entity.BusinessMember{ID: m.ID.String(), Email: m.Email, Name: m.DisplayName, Role: m.Role, CreatedAt: m.CreatedAt}
		if m.LastLoginAt.Valid {
			at := m.LastLoginAt.Time
			member.LastLoginAt = &at
		}
		team.Members = append(team.Members, member)
	}
	invites, err := p.queries.ListBusinessInvites(ctx, id)
	if err != nil {
		return team, err
	}
	for _, i := range invites {
		team.Invites = append(team.Invites, entity.BusinessInvite{ID: i.ID.String(), Email: i.Email, Role: i.Role, ExpiresAt: i.ExpiresAt})
	}
	return team, nil
}

// invite stores a link, unless the person belongs to a different business.
func invite(ctx context.Context, q *sqlcgen.Queries, business uuid.UUID, email string, role usecase.BusinessRole, tokenHash string, expiresAt time.Time) error {
	m, err := q.BusinessMemberByEmail(ctx, email)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err == nil && m.UserID != business {
		return usecase.ErrDuplicateEmail
	}
	if err != nil { // someone new
		n, err := q.CountBusinessTeam(ctx, business)
		if err != nil {
			return err
		}
		if n >= usecase.MaxBusinessTeam {
			return usecase.ErrTeamFull
		}
	}
	return q.UpsertBusinessInvite(ctx, sqlcgen.UpsertBusinessInviteParams{
		UserID: business, Email: email, Role: string(role), TokenHash: tokenHash, ExpiresAt: expiresAt,
	})
}

func (p *Postgres) InviteToBusiness(ctx context.Context, actor usecase.BusinessIdentity, email string, role usecase.BusinessRole, tokenHash string, expiresAt time.Time) error {
	return p.asMember(ctx, actor, ownersOnly, func(q *sqlcgen.Queries, business, _ uuid.UUID) error {
		return invite(ctx, q, business, email, role, tokenHash, expiresAt)
	})
}

func (p *Postgres) CancelBusinessInvite(ctx context.Context, actor usecase.BusinessIdentity, inviteID string) error {
	id, err := uuid.Parse(inviteID)
	if err != nil {
		return usecase.ErrNotFound
	}
	return p.asMember(ctx, actor, ownersOnly, func(q *sqlcgen.Queries, business, _ uuid.UUID) error {
		return oneRow(q.DeleteBusinessInvite(ctx, sqlcgen.DeleteBusinessInviteParams{ID: id, UserID: business}))
	})
}

func oneRow(n int64, err error) error {
	if err == nil && n == 0 {
		return usecase.ErrNotFound
	}
	return err
}

func (p *Postgres) BusinessInviteDetails(ctx context.Context, tokenHash string) (entity.InviteDetails, error) {
	i, err := p.queries.BusinessInviteByToken(ctx, tokenHash)
	if errors.Is(err, sql.ErrNoRows) {
		return entity.InviteDetails{}, usecase.ErrInviteNotFound
	}
	if err != nil {
		return entity.InviteDetails{}, err
	}
	return entity.InviteDetails{BusinessName: i.BusinessName, Email: i.Email, Role: i.Role, IsMember: i.IsMember}, nil
}

func (p *Postgres) AcceptBusinessInvite(ctx context.Context, tokenHash, name, passwordHash string) (string, error) {
	var memberID uuid.UUID
	err := p.inTx(ctx, func(q *sqlcgen.Queries) error {
		// Taking the row first means a link can only ever be used once.
		i, err := q.TakeBusinessInvite(ctx, tokenHash)
		if errors.Is(err, sql.ErrNoRows) {
			return usecase.ErrInviteNotFound
		}
		if err != nil {
			return err
		}
		m, err := q.BusinessMemberByEmail(ctx, i.Email)
		if err == nil {
			if m.UserID != i.UserID {
				return usecase.ErrDuplicateEmail
			}
			memberID = m.ID
			return setPassword(ctx, q, m.ID, passwordHash, "")
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if name == "" { // they left the team after this page was opened
			return usecase.ErrInvalidName
		}
		memberID, err = q.InsertBusinessMember(ctx, sqlcgen.InsertBusinessMemberParams{
			UserID: i.UserID, Email: i.Email, DisplayName: name, PasswordHash: passwordHash, Role: i.Role,
		})
		return err
	})
	if isUniqueViolation(err) {
		return "", usecase.ErrDuplicateEmail
	}
	return memberID.String(), err
}

func (p *Postgres) SetBusinessRole(ctx context.Context, actor usecase.BusinessIdentity, memberID string, role usecase.BusinessRole) error {
	id, err := uuid.Parse(memberID)
	if err != nil {
		return usecase.ErrNotFound
	}
	return p.asMember(ctx, actor, ownersOnly, func(q *sqlcgen.Queries, business, self uuid.UUID) error {
		if id == self {
			return usecase.ErrChangingYourself
		}
		return oneRow(q.SetBusinessRole(ctx, sqlcgen.SetBusinessRoleParams{ID: id, UserID: business, Role: string(role)}))
	})
}

func (p *Postgres) RemoveBusinessMember(ctx context.Context, actor usecase.BusinessIdentity, memberID string) error {
	id, err := uuid.Parse(memberID)
	if err != nil {
		return usecase.ErrNotFound
	}
	return p.asMember(ctx, actor, ownersOnly, func(q *sqlcgen.Queries, business, self uuid.UUID) error {
		if id == self {
			return usecase.ErrChangingYourself
		}
		email, err := q.DeleteBusinessMember(ctx, sqlcgen.DeleteBusinessMemberParams{ID: id, UserID: business})
		if errors.Is(err, sql.ErrNoRows) {
			return usecase.ErrNotFound
		}
		if err != nil {
			return err
		}
		// An open link would let them straight back in.
		return q.DeleteBusinessInviteFor(ctx, sqlcgen.DeleteBusinessInviteForParams{UserID: business, Email: email})
	})
}

func (p *Postgres) BusinessAPIKeys(ctx context.Context, userID string) ([]entity.BusinessAPIKey, error) {
	id, err := uuid.Parse(userID)
	if err != nil {
		return nil, fmt.Errorf("invalid user id %q: %w", userID, err)
	}
	rows, err := p.queries.ListBusinessAPIKeys(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]entity.BusinessAPIKey, len(rows))
	for i, r := range rows {
		out[i] = entity.BusinessAPIKey{
			ID: r.ID.String(), Name: fromNull(r.Name), Hint: fromNull(r.Hint), Environment: r.Environment,
			Active: r.Active, CreatedBy: fromNull(r.CreatedBy), CreatedAt: r.CreatedAt,
		}
	}
	return out, nil
}

// CreateBusinessAPIKey only makes sandbox keys: everything runs on the test network.
func (p *Postgres) CreateBusinessAPIKey(ctx context.Context, actor usecase.BusinessIdentity, name string) (string, string, error) {
	raw, err := generateRawAPIKey("sandbox")
	if err != nil {
		return "", "", err
	}
	hint := raw[len(raw)-4:]
	var id uuid.UUID
	err = p.asMember(ctx, actor, writers, func(q *sqlcgen.Queries, business, member uuid.UUID) error {
		n, err := q.CountActiveAPIKeys(ctx, business)
		if err != nil {
			return err
		}
		if n >= usecase.MaxBusinessAPIKeys {
			return usecase.ErrTooManyKeys
		}
		id, err = q.InsertBusinessAPIKey(ctx, sqlcgen.InsertBusinessAPIKeyParams{
			UserID: business, KeyHash: hashAPIKey(raw), Name: toNull(&name), Hint: toNull(&hint),
			CreatedBy: uuid.NullUUID{UUID: member, Valid: true},
		})
		return err
	})
	if err != nil {
		return "", "", err
	}
	return raw, id.String(), nil
}

func (p *Postgres) RevokeBusinessAPIKey(ctx context.Context, actor usecase.BusinessIdentity, keyID string) error {
	id, err := uuid.Parse(keyID)
	if err != nil {
		return usecase.ErrNotFound
	}
	return p.asMember(ctx, actor, writers, func(q *sqlcgen.Queries, business, _ uuid.UUID) error {
		return oneRow(q.RevokeBusinessAPIKey(ctx, sqlcgen.RevokeBusinessAPIKeyParams{ID: id, UserID: business}))
	})
}

// CreateOwnerLink lets staff hand a business to its owner, or let a locked-out
// owner back in. It always goes to the email on the account.
func (b *postgresAdminMutationTx) CreateOwnerLink(ctx context.Context, meta usecase.AdminMutationMeta, customerID, tokenHash string, expiresAt time.Time) (string, error) {
	id, err := uuid.Parse(customerID)
	if err != nil {
		return "", usecase.ErrCustomerNotFound
	}
	customer, err := b.q.GetCustomer(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", usecase.ErrCustomerNotFound
	}
	if err != nil {
		return "", err
	}
	email := strings.ToLower(customer.Email)
	if err := invite(ctx, b.q, id, email, usecase.BusinessOwner, tokenHash, expiresAt); err != nil {
		return "", err
	}
	detail, err := json.Marshal(map[string]string{"email": email})
	if err != nil {
		return "", err
	}
	return email, b.writeAudit(ctx, meta, "customer.owner_link", "users", customerID, detail)
}
