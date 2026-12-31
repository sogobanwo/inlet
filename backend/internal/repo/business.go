package repo

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/sqlc-dev/pqtype"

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
	anyRole    = []usecase.BusinessRole{usecase.BusinessOwner, usecase.BusinessDeveloper, usecase.BusinessViewer}
	ownersOnly = []usecase.BusinessRole{usecase.BusinessOwner}
	writers    = []usecase.BusinessRole{usecase.BusinessOwner, usecase.BusinessDeveloper}
)

// record keeps what someone did, for their business to look back on.
func record(ctx context.Context, q *sqlcgen.Queries, business uuid.UUID, name, email, action, detail string) error {
	return q.InsertBusinessEvent(ctx, sqlcgen.InsertBusinessEventParams{
		UserID: business, ActorName: name, ActorEmail: email, Action: action, Detail: detail,
	})
}

// addCode stores a code and its email, within the hourly limit for the address.
func addCode(ctx context.Context, q *sqlcgen.Queries, row sqlcgen.InsertBusinessCodeParams, mail usecase.Email) error {
	if err := q.DeleteExpiredBusinessCodes(ctx); err != nil {
		return err
	}
	if err := underCodeLimit(ctx, q, row.Email, row.Purpose); err != nil {
		return err
	}
	if err := q.InsertBusinessCode(ctx, row); err != nil {
		return err
	}
	return queueEmail(ctx, q, mail)
}

func underCodeLimit(ctx context.Context, q *sqlcgen.Queries, email, purpose string) error {
	if err := q.LockBusinessCodes(ctx, email); err != nil {
		return err
	}
	n, err := q.CountBusinessCodesSent(ctx, sqlcgen.CountBusinessCodesSentParams{Email: email, IsSignIn: purpose == usecase.CodeForSignIn})
	if err == nil && n >= usecase.MaxCodesPerHour {
		return usecase.ErrTooManyCodes
	}
	return err
}

func (p *Postgres) StartSignUp(ctx context.Context, email string, signUp usecase.PendingSignUp, code usecase.NewCode, confirm, taken usecase.Email) error {
	details, err := json.Marshal(signUp)
	if err != nil {
		return err
	}
	return p.inTx(ctx, func(q *sqlcgen.Queries) error {
		row := sqlcgen.InsertBusinessCodeParams{
			TokenHash: code.TokenHash, Purpose: usecase.CodeForSignUp, Email: email, CodeHash: code.CodeHash, ExpiresAt: code.ExpiresAt,
			Signup: pqtype.NullRawMessage{RawMessage: details, Valid: true},
		}
		_, err := q.UnclaimedBusinessByEmail(ctx, email)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err != nil { // not an account that staff made for them
			used, err := q.BusinessEmailTaken(ctx, email)
			if err != nil {
				return err
			}
			if used {
				row.Purpose, row.Signup, confirm = usecase.CodeForTaken, pqtype.NullRawMessage{}, taken
			}
		}
		return addCode(ctx, q, row, confirm)
	})
}

func (p *Postgres) StartSignIn(ctx context.Context, memberID, email string, code usecase.NewCode, mail usecase.Email) error {
	id, err := uuid.Parse(memberID)
	if err != nil {
		return fmt.Errorf("invalid member id %q: %w", memberID, err)
	}
	return p.inTx(ctx, func(q *sqlcgen.Queries) error {
		return addCode(ctx, q, sqlcgen.InsertBusinessCodeParams{
			TokenHash: code.TokenHash, Purpose: usecase.CodeForSignIn, Email: email, CodeHash: code.CodeHash, ExpiresAt: code.ExpiresAt,
			MemberID: uuid.NullUUID{UUID: id, Valid: true},
		}, mail)
	})
}

// liveCode locks a code that can still be used.
func liveCode(ctx context.Context, q *sqlcgen.Queries, tokenHash string) (sqlcgen.BusinessCodeForUpdateRow, error) {
	c, err := q.BusinessCodeForUpdate(ctx, tokenHash)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && c.Attempts >= usecase.MaxCodeAttempts) {
		return c, usecase.ErrCodeEnded
	}
	return c, err
}

func (p *Postgres) ReplaceBusinessCode(ctx context.Context, code usecase.NewCode, mail func(purpose, email string) usecase.Email) error {
	return p.inTx(ctx, func(q *sqlcgen.Queries) error {
		c, err := liveCode(ctx, q, code.TokenHash)
		if err != nil {
			return err
		}
		if time.Since(c.SentAt) < usecase.CodeResendAfter {
			return usecase.ErrCodeTooSoon
		}
		if c.Sends >= usecase.MaxCodeSends {
			return usecase.ErrTooManyCodes
		}
		if err := underCodeLimit(ctx, q, c.Email, c.Purpose); err != nil {
			return err
		}
		if err := q.ReplaceBusinessCode(ctx, sqlcgen.ReplaceBusinessCodeParams{TokenHash: code.TokenHash, CodeHash: code.CodeHash, ExpiresAt: code.ExpiresAt}); err != nil {
			return err
		}
		return queueEmail(ctx, q, mail(c.Purpose, c.Email))
	})
}

func (p *Postgres) ConfirmBusinessCode(ctx context.Context, tokenHash, codeHash string, session usecase.NewSession, alert func(email string) usecase.Email) error {
	wrong := false
	err := p.inTx(ctx, func(q *sqlcgen.Queries) error {
		c, err := liveCode(ctx, q, tokenHash)
		if err != nil {
			return err
		}
		if c.Purpose == usecase.CodeForTaken || subtle.ConstantTimeCompare([]byte(c.CodeHash), []byte(codeHash)) != 1 {
			wrong = true // without an error, so that the count is kept
			return q.CountBusinessCodeAttempt(ctx, tokenHash)
		}
		if err := q.DeleteBusinessCode(ctx, tokenHash); err != nil {
			return err
		}
		if c.Purpose == usecase.CodeForSignUp {
			return createBusiness(ctx, q, c.Email, c.Signup.RawMessage, session)
		}
		m, err := q.BusinessMemberByID(ctx, c.MemberID.UUID)
		if err != nil {
			return err
		}
		if err := addSession(ctx, q, m.ID, session); err != nil {
			return err
		}
		if err := record(ctx, q, m.UserID, m.DisplayName, m.Email, "signin.new_device", ""); err != nil {
			return err
		}
		return queueEmail(ctx, q, alert(m.Email))
	})
	if isUniqueViolation(err) {
		return usecase.ErrDuplicateEmail
	}
	if err == nil && wrong {
		return usecase.ErrWrongCode
	}
	return err
}

// createBusiness runs once the email is confirmed. If staff had already made an
// account for this email, its owner takes that one over.
func createBusiness(ctx context.Context, q *sqlcgen.Queries, email string, details []byte, session usecase.NewSession) error {
	var signUp usecase.PendingSignUp
	if err := json.Unmarshal(details, &signUp); err != nil {
		return err
	}
	existing, err := q.UnclaimedBusinessByEmail(ctx, email)
	business := existing.ID
	if errors.Is(err, sql.ErrNoRows) {
		business, err = q.CreateCustomer(ctx, sqlcgen.CreateCustomerParams{Email: email, OrgName: toNull(&signUp.BusinessName)})
	}
	if err != nil {
		return err
	}
	member, err := q.InsertBusinessMember(ctx, sqlcgen.InsertBusinessMemberParams{
		UserID: business, Email: email, DisplayName: signUp.Name, PasswordHash: signUp.PasswordHash, Role: string(usecase.BusinessOwner),
	})
	if err != nil {
		return err
	}
	if err := record(ctx, q, business, signUp.Name, email, "business.created", ""); err != nil {
		return err
	}
	return addSession(ctx, q, member, session)
}

func addSession(ctx context.Context, q *sqlcgen.Queries, member uuid.UUID, s usecase.NewSession) error {
	if err := q.DeleteExpiredBusinessSessions(ctx); err != nil {
		return err
	}
	if err := q.InsertBusinessSession(ctx, sqlcgen.InsertBusinessSessionParams{TokenHash: s.TokenHash, MemberID: member, ExpiresAt: s.ExpiresAt}); err != nil {
		return err
	}
	if s.DeviceHash != "" {
		if err := q.DeleteExpiredBusinessDevices(ctx); err != nil {
			return err
		}
		if err := q.InsertBusinessDevice(ctx, sqlcgen.InsertBusinessDeviceParams{TokenHash: s.DeviceHash, MemberID: member, ExpiresAt: s.DeviceExpires}); err != nil {
			return err
		}
	}
	return q.TouchBusinessLogin(ctx, member)
}

func (p *Postgres) IsBusinessDevice(ctx context.Context, memberID, deviceHash string) (bool, error) {
	id, err := uuid.Parse(memberID)
	if err != nil {
		return false, fmt.Errorf("invalid member id %q: %w", memberID, err)
	}
	return p.queries.IsBusinessDevice(ctx, sqlcgen.IsBusinessDeviceParams{TokenHash: deviceHash, MemberID: id})
}

func (p *Postgres) BusinessEvents(ctx context.Context, userID string) ([]entity.BusinessEvent, error) {
	id, err := uuid.Parse(userID)
	if err != nil {
		return nil, fmt.Errorf("invalid user id %q: %w", userID, err)
	}
	rows, err := p.queries.ListBusinessEvents(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]entity.BusinessEvent, len(rows))
	for i, r := range rows {
		out[i] = entity.BusinessEvent{ID: r.ID.String(), ActorName: r.ActorName, ActorEmail: r.ActorEmail, Action: r.Action, Detail: r.Detail, CreatedAt: r.CreatedAt}
	}
	return out, nil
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

func (p *Postgres) CreateBusinessSession(ctx context.Context, memberID string, session usecase.NewSession) error {
	id, err := uuid.Parse(memberID)
	if err != nil {
		return fmt.Errorf("invalid member id %q: %w", memberID, err)
	}
	return p.inTx(ctx, func(q *sqlcgen.Queries) error { return addSession(ctx, q, id, session) })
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

func (p *Postgres) SetBusinessPassword(ctx context.Context, actor usecase.BusinessIdentity, passwordHash, keepTokenHash string, alert usecase.Email) error {
	return p.asMember(ctx, actor, anyRole, func(q *sqlcgen.Queries, business, member uuid.UUID) error {
		return setPassword(ctx, q, business, member, actor.Name, actor.Email, passwordHash, keepTokenHash, alert)
	})
}

// setPassword also signs the person out elsewhere and forgets their devices.
func setPassword(ctx context.Context, q *sqlcgen.Queries, business, member uuid.UUID, name, email, passwordHash, keepTokenHash string, alert usecase.Email) error {
	if err := q.SetBusinessPassword(ctx, sqlcgen.SetBusinessPasswordParams{ID: member, PasswordHash: passwordHash}); err != nil {
		return err
	}
	if err := q.DeleteBusinessMemberSessions(ctx, sqlcgen.DeleteBusinessMemberSessionsParams{MemberID: member, Keep: keepTokenHash}); err != nil {
		return err
	}
	if err := q.DeleteBusinessMemberDevices(ctx, member); err != nil {
		return err
	}
	if err := record(ctx, q, business, name, email, "password.changed", ""); err != nil {
		return err
	}
	return queueEmail(ctx, q, alert)
}

func (p *Postgres) StartPasswordReset(ctx context.Context, email, tokenHash string, expiresAt time.Time, mail usecase.Email) error {
	found, err := p.queries.BusinessMemberByEmail(ctx, email)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return p.inTx(ctx, func(q *sqlcgen.Queries) error {
		// Under the lock, so that a link can't outlive someone being removed.
		if _, err := q.LockBusiness(ctx, found.UserID); err != nil {
			return err
		}
		m, err := q.BusinessMemberByEmail(ctx, email)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && m.UserID != found.UserID) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := q.UpsertBusinessInvite(ctx, sqlcgen.UpsertBusinessInviteParams{UserID: m.UserID, Email: email, Role: m.Role, TokenHash: tokenHash, ExpiresAt: expiresAt}); err != nil {
			return err
		}
		return queueEmail(ctx, q, mail)
	})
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

func (p *Postgres) InviteToBusiness(ctx context.Context, actor usecase.BusinessIdentity, email string, role usecase.BusinessRole, tokenHash string, expiresAt time.Time, mail usecase.Email) error {
	return p.asMember(ctx, actor, ownersOnly, func(q *sqlcgen.Queries, business, _ uuid.UUID) error {
		m, err := q.BusinessMemberByEmail(ctx, email)
		if err == nil && m.UserID == business {
			return usecase.ErrAlreadyInTeam
		}
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err := invite(ctx, q, business, email, role, tokenHash, expiresAt); err != nil {
			return err
		}
		if err := record(ctx, q, business, actor.Name, actor.Email, "team.invited", email+" as "+string(role)); err != nil {
			return err
		}
		return queueEmail(ctx, q, mail)
	})
}

func (p *Postgres) CancelBusinessInvite(ctx context.Context, actor usecase.BusinessIdentity, inviteID string) error {
	id, err := uuid.Parse(inviteID)
	if err != nil {
		return usecase.ErrNotFound
	}
	return p.asMember(ctx, actor, ownersOnly, func(q *sqlcgen.Queries, business, _ uuid.UUID) error {
		email, err := q.DeleteBusinessInvite(ctx, sqlcgen.DeleteBusinessInviteParams{ID: id, UserID: business})
		if err != nil {
			return orNotFound(err)
		}
		return record(ctx, q, business, actor.Name, actor.Email, "team.invite_cancelled", email)
	})
}

func orNotFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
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

func (p *Postgres) AcceptBusinessInvite(ctx context.Context, tokenHash, name, passwordHash string, session usecase.NewSession, passwordChanged func(email string) usecase.Email) error {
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
			if err := setPassword(ctx, q, m.UserID, m.ID, m.DisplayName, i.Email, passwordHash, "", passwordChanged(i.Email)); err != nil {
				return err
			}
			return addSession(ctx, q, m.ID, session)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if name == "" { // they left the team after this page was opened
			return usecase.ErrInvalidName
		}
		member, err := q.InsertBusinessMember(ctx, sqlcgen.InsertBusinessMemberParams{
			UserID: i.UserID, Email: i.Email, DisplayName: name, PasswordHash: passwordHash, Role: i.Role,
		})
		if err != nil {
			return err
		}
		if err := record(ctx, q, i.UserID, name, i.Email, "team.joined", i.Role); err != nil {
			return err
		}
		return addSession(ctx, q, member, session)
	})
	if isUniqueViolation(err) {
		return usecase.ErrDuplicateEmail
	}
	return err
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
		name, err := q.SetBusinessRole(ctx, sqlcgen.SetBusinessRoleParams{ID: id, UserID: business, Role: string(role)})
		if err != nil {
			return orNotFound(err)
		}
		return record(ctx, q, business, actor.Name, actor.Email, "team.role_changed", name+" to "+string(role))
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
		gone, err := q.DeleteBusinessMember(ctx, sqlcgen.DeleteBusinessMemberParams{ID: id, UserID: business})
		if err != nil {
			return orNotFound(err)
		}
		// An open link would let them straight back in.
		if err := q.DeleteBusinessInviteFor(ctx, sqlcgen.DeleteBusinessInviteForParams{UserID: business, Email: gone.Email}); err != nil {
			return err
		}
		if err := q.MoveBusinessContact(ctx, sqlcgen.MoveBusinessContactParams{ID: business, FromEmail: gone.Email, ToEmail: actor.Email}); err != nil {
			return err
		}
		return record(ctx, q, business, actor.Name, actor.Email, "team.removed", gone.DisplayName+" ("+gone.Email+")")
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

func emailOwners(ctx context.Context, q *sqlcgen.Queries, business uuid.UUID, mail func(owner string) usecase.Email) error {
	owners, err := q.BusinessOwnerEmails(ctx, business)
	if err != nil {
		return err
	}
	for _, owner := range owners {
		if err := queueEmail(ctx, q, mail(owner)); err != nil {
			return err
		}
	}
	return nil
}

// CreateBusinessAPIKey only makes sandbox keys: everything runs on the test network.
func (p *Postgres) CreateBusinessAPIKey(ctx context.Context, actor usecase.BusinessIdentity, name string, alert func(owner string) usecase.Email) (string, string, error) {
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
		if err != nil {
			return err
		}
		if err := record(ctx, q, business, actor.Name, actor.Email, "key.created", name); err != nil {
			return err
		}
		return emailOwners(ctx, q, business, alert)
	})
	if err != nil {
		return "", "", err
	}
	return raw, id.String(), nil
}

func (p *Postgres) RevokeBusinessAPIKey(ctx context.Context, actor usecase.BusinessIdentity, keyID string, alert func(owner, key string) usecase.Email) error {
	id, err := uuid.Parse(keyID)
	if err != nil {
		return usecase.ErrNotFound
	}
	return p.asMember(ctx, actor, writers, func(q *sqlcgen.Queries, business, _ uuid.UUID) error {
		name, err := q.RevokeBusinessAPIKey(ctx, sqlcgen.RevokeBusinessAPIKeyParams{ID: id, UserID: business})
		if err != nil {
			return orNotFound(err)
		}
		if err := record(ctx, q, business, actor.Name, actor.Email, "key.revoked", name); err != nil {
			return err
		}
		return emailOwners(ctx, q, business, func(owner string) usecase.Email { return alert(owner, name) })
	})
}

// CreateOwnerLink emails a link that lets staff hand a business to its owner, or let a locked-out
// owner back in. It always goes to the email on the account.
func (b *postgresAdminMutationTx) CreateOwnerLink(ctx context.Context, meta usecase.AdminMutationMeta, customerID, tokenHash string, expiresAt time.Time, mail func(email string) usecase.Email) (string, error) {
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
	if err := queueEmail(ctx, b.q, mail(email)); err != nil {
		return "", err
	}
	detail, err := json.Marshal(map[string]string{"email": email})
	if err != nil {
		return "", err
	}
	return email, b.writeAudit(ctx, meta, "customer.owner_link", "users", customerID, detail)
}
