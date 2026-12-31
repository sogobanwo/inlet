package usecase

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"github.com/jes-labs/inlet/internal/entity"
)

// BusinessRole mirrors the CHECK constraint on business_members.role.
type BusinessRole string

const (
	BusinessOwner     BusinessRole = "owner"     // everything, including the team
	BusinessDeveloper BusinessRole = "developer" // keys, wallets, routes and webhooks
	BusinessViewer    BusinessRole = "viewer"    // looks, changes nothing
)

func (r BusinessRole) Valid() bool {
	return r == BusinessOwner || r == BusinessDeveloper || r == BusinessViewer
}

// CanWrite reports whether the role may change anything at all.
func (r BusinessRole) CanWrite() bool { return r == BusinessOwner || r == BusinessDeveloper }

const (
	businessSessionTTL = 12 * time.Hour
	businessInviteTTL  = 7 * 24 * time.Hour

	minPasswordLength = 10
	maxPasswordBytes  = 72 // bcrypt reads no further
	maxNameLength     = 100
	maxEmailLength    = 255

	MaxBusinessTeam    = 50
	MaxBusinessAPIKeys = 20
)

var (
	ErrInvalidEmail     = errors.New("enter a valid email address")
	ErrInvalidName      = errors.New("enter a name of up to 100 characters")
	ErrWeakPassword     = errors.New("use a password of 10 to 72 characters")
	ErrInvalidRole      = errors.New("role must be owner, developer or viewer")
	ErrInviteNotFound   = errors.New("this link has expired or was already used")
	ErrWrongPassword    = errors.New("your current password is not right")
	ErrChangingYourself = errors.New("you can't change your own role or remove yourself")
	ErrTeamFull         = errors.New("a business can have up to 50 people and open invites")
	ErrTooManyKeys      = errors.New("a business can have up to 20 active keys, revoke one first")
)

// BusinessIdentity is the person behind a dashboard session.
type BusinessIdentity struct {
	MemberID     string       `json:"id"`
	UserID       string       `json:"-"`
	Email        string       `json:"email"`
	Name         string       `json:"name"`
	Role         BusinessRole `json:"role"`
	BusinessName string       `json:"business_name"`
}

// BusinessStore keeps business accounts. Methods that take an actor check,
// in the same transaction, that the actor still holds a role that allows it.
type BusinessStore interface {
	CreateBusiness(ctx context.Context, businessName, name, email, passwordHash string) (memberID string, err error)
	BusinessCredentials(ctx context.Context, email string) (memberID, passwordHash string, found bool, err error)
	CreateBusinessSession(ctx context.Context, memberID, tokenHash string, expiresAt time.Time) error
	BusinessSession(ctx context.Context, tokenHash string) (*BusinessIdentity, error)
	EndBusinessSession(ctx context.Context, tokenHash string) error
	BusinessPasswordHash(ctx context.Context, memberID string) (string, error)
	SetBusinessPassword(ctx context.Context, memberID, passwordHash, keepTokenHash string) error

	BusinessTeam(ctx context.Context, userID string) (entity.BusinessTeam, error)
	InviteToBusiness(ctx context.Context, actor BusinessIdentity, email string, role BusinessRole, tokenHash string, expiresAt time.Time) error
	CancelBusinessInvite(ctx context.Context, actor BusinessIdentity, inviteID string) error
	BusinessInviteDetails(ctx context.Context, tokenHash string) (entity.InviteDetails, error)
	AcceptBusinessInvite(ctx context.Context, tokenHash, name, passwordHash string) (memberID string, err error)
	SetBusinessRole(ctx context.Context, actor BusinessIdentity, memberID string, role BusinessRole) error
	RemoveBusinessMember(ctx context.Context, actor BusinessIdentity, memberID string) error

	BusinessAPIKeys(ctx context.Context, userID string) ([]entity.BusinessAPIKey, error)
	CreateBusinessAPIKey(ctx context.Context, actor BusinessIdentity, name string) (rawKey, id string, err error)
	RevokeBusinessAPIKey(ctx context.Context, actor BusinessIdentity, keyID string) error
}

// BusinessService lets businesses sign up, sign in, and run their own team and
// keys. Session and invite tokens are shown once; only their hashes are kept.
type BusinessService struct {
	store BusinessStore
	// Compared against when an email is unknown, so both answers take as long.
	decoyHash []byte
}

func NewBusinessService(store BusinessStore) (*BusinessService, error) {
	decoy, err := bcrypt.GenerateFromPassword([]byte("nobody has this password"), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	return &BusinessService{store: store, decoyHash: decoy}, nil
}

// NormalizeEmail is how emails are stored and looked up.
func NormalizeEmail(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email || len(email) > maxEmailLength {
		return "", ErrInvalidEmail
	}
	return email, nil
}

func cleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); !utf8.ValidString(name) || n == 0 || n > maxNameLength || strings.ContainsRune(name, 0) {
		return "", ErrInvalidName
	}
	return name, nil
}

func newPasswordHash(password string) (string, error) {
	if utf8.RuneCountInString(password) < minPasswordLength || len(password) > maxPasswordBytes {
		return "", ErrWeakPassword
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}

func (s *BusinessService) SignUp(ctx context.Context, businessName, name, email, password string) (string, error) {
	businessName, err := cleanName(businessName)
	if err != nil {
		return "", err
	}
	if name, err = cleanName(name); err != nil {
		return "", err
	}
	if email, err = NormalizeEmail(email); err != nil {
		return "", err
	}
	hash, err := newPasswordHash(password)
	if err != nil {
		return "", err
	}
	memberID, err := s.store.CreateBusiness(ctx, businessName, name, email, hash)
	if err != nil {
		return "", err
	}
	return s.startSession(ctx, memberID)
}

func (s *BusinessService) SignIn(ctx context.Context, email, password string) (string, error) {
	email, err := NormalizeEmail(email)
	if err != nil {
		return "", ErrInvalidCredentials
	}
	memberID, hash, found, err := s.store.BusinessCredentials(ctx, email)
	if err != nil {
		return "", err
	}
	if !found {
		_ = bcrypt.CompareHashAndPassword(s.decoyHash, []byte(password))
		return "", ErrInvalidCredentials
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return "", ErrInvalidCredentials
	}
	return s.startSession(ctx, memberID)
}

func (s *BusinessService) startSession(ctx context.Context, memberID string) (string, error) {
	token, err := randomToken()
	if err != nil {
		return "", err
	}
	token = "inlet_session_" + token
	return token, s.store.CreateBusinessSession(ctx, memberID, sha256Hex(token), time.Now().Add(businessSessionTTL))
}

// Session returns who a token belongs to, or nil if it is not a live session.
func (s *BusinessService) Session(ctx context.Context, token string) (*BusinessIdentity, error) {
	return s.store.BusinessSession(ctx, sha256Hex(token))
}

func (s *BusinessService) SignOut(ctx context.Context, token string) error {
	return s.store.EndBusinessSession(ctx, sha256Hex(token))
}

// ChangePassword signs the person out everywhere except this session.
func (s *BusinessService) ChangePassword(ctx context.Context, who BusinessIdentity, token, current, next string) error {
	hash, err := s.store.BusinessPasswordHash(ctx, who.MemberID)
	if err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(current)) != nil {
		return ErrWrongPassword
	}
	nextHash, err := newPasswordHash(next)
	if err != nil {
		return err
	}
	return s.store.SetBusinessPassword(ctx, who.MemberID, nextHash, sha256Hex(token))
}

func (s *BusinessService) Team(ctx context.Context, who BusinessIdentity) (entity.BusinessTeam, error) {
	return s.store.BusinessTeam(ctx, who.UserID)
}

// NewInviteToken makes the secret in an invite link, and what to store of it.
func NewInviteToken() (token, hash string, expiresAt time.Time, err error) {
	token, err = randomToken()
	return token, sha256Hex(token), time.Now().Add(businessInviteTTL), err
}

// Invite makes a link that adds someone to the team. For someone already in it,
// the link sets a new password instead and their role stays as it is.
func (s *BusinessService) Invite(ctx context.Context, who BusinessIdentity, email string, role BusinessRole) (string, time.Time, error) {
	email, err := NormalizeEmail(email)
	if err != nil {
		return "", time.Time{}, err
	}
	if !role.Valid() {
		return "", time.Time{}, ErrInvalidRole
	}
	token, hash, expiresAt, err := NewInviteToken()
	if err != nil {
		return "", time.Time{}, err
	}
	return token, expiresAt, s.store.InviteToBusiness(ctx, who, email, role, hash, expiresAt)
}

func (s *BusinessService) CancelInvite(ctx context.Context, who BusinessIdentity, inviteID string) error {
	return s.store.CancelBusinessInvite(ctx, who, inviteID)
}

func (s *BusinessService) InviteDetails(ctx context.Context, token string) (entity.InviteDetails, error) {
	return s.store.BusinessInviteDetails(ctx, sha256Hex(token))
}

func (s *BusinessService) AcceptInvite(ctx context.Context, token, name, password string) (string, error) {
	details, err := s.InviteDetails(ctx, token)
	if err != nil {
		return "", err
	}
	if !details.IsMember {
		if name, err = cleanName(name); err != nil {
			return "", err
		}
	}
	hash, err := newPasswordHash(password)
	if err != nil {
		return "", err
	}
	memberID, err := s.store.AcceptBusinessInvite(ctx, sha256Hex(token), name, hash)
	if err != nil {
		return "", err
	}
	return s.startSession(ctx, memberID)
}

func (s *BusinessService) SetRole(ctx context.Context, who BusinessIdentity, memberID string, role BusinessRole) error {
	if !role.Valid() {
		return ErrInvalidRole
	}
	// An owner can't touch themselves, so a business always keeps one.
	if memberID == who.MemberID {
		return ErrChangingYourself
	}
	return s.store.SetBusinessRole(ctx, who, memberID, role)
}

func (s *BusinessService) RemoveMember(ctx context.Context, who BusinessIdentity, memberID string) error {
	if memberID == who.MemberID {
		return ErrChangingYourself
	}
	return s.store.RemoveBusinessMember(ctx, who, memberID)
}

func (s *BusinessService) APIKeys(ctx context.Context, who BusinessIdentity) ([]entity.BusinessAPIKey, error) {
	return s.store.BusinessAPIKeys(ctx, who.UserID)
}

func (s *BusinessService) CreateAPIKey(ctx context.Context, who BusinessIdentity, name string) (rawKey, id string, err error) {
	if name, err = cleanName(name); err != nil {
		return "", "", err
	}
	return s.store.CreateBusinessAPIKey(ctx, who, name)
}

func (s *BusinessService) RevokeAPIKey(ctx context.Context, who BusinessIdentity, keyID string) error {
	return s.store.RevokeBusinessAPIKey(ctx, who, keyID)
}
