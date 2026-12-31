package usecase

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"net/mail"
	"strings"
	"time"
	"unicode"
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
	businessCodeTTL    = 10 * time.Minute
	businessDeviceTTL  = 30 * 24 * time.Hour
	passwordResetTTL   = time.Hour

	// Per code request, however often its code is replaced.
	MaxCodeAttempts = 5
	MaxCodeSends    = 3
	CodeResendAfter = 30 * time.Second
	// Per email. Together with MaxCodeAttempts this is what stops guessing.
	MaxCodesPerHour = 6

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
	ErrAlreadyInTeam    = errors.New("this person is already in your team")
	ErrWrongCode        = errors.New("that code isn't right")
	ErrCodeEnded        = errors.New("this code has expired or was tried too often")
	ErrCodeTooSoon      = errors.New("wait 30 seconds before asking for another code")
	ErrTooManyCodes     = errors.New("too many codes were sent to this email")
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

// Why a code was sent. These mirror the CHECK on business_codes.purpose.
const (
	CodeForSignUp = "signup"
	CodeForSignIn = "signin"
	CodeForTaken  = "taken" // a sign-up with an email that has an account
)

// NewCode is what to keep of a code that is about to be emailed.
type NewCode struct {
	TokenHash, CodeHash string
	ExpiresAt           time.Time
}

// NewSession is what to keep of a session and, when the person has just proved
// that the email is theirs, of the device they did it on.
type NewSession struct {
	TokenHash     string
	ExpiresAt     time.Time
	DeviceHash    string // empty to leave devices as they are
	DeviceExpires time.Time
}

// PendingSignUp is an account that is made once its email is confirmed.
type PendingSignUp struct {
	BusinessName string `json:"business_name"`
	Name         string `json:"name"`
	PasswordHash string `json:"password_hash"`
}

// BusinessStore keeps business accounts. Methods that take an actor check,
// in the same transaction, that the actor still holds a role that allows it.
// Emails are queued in the same transaction as what they are about.
type BusinessStore interface {
	// StartSignUp stores a code. If the email already has an account it queues
	// taken instead of confirm, and no code will ever be right.
	StartSignUp(ctx context.Context, email string, signUp PendingSignUp, code NewCode, confirm, taken Email) error
	StartSignIn(ctx context.Context, memberID, email string, code NewCode, mail Email) error
	ReplaceBusinessCode(ctx context.Context, code NewCode, mail func(purpose, email string) Email) error
	ConfirmBusinessCode(ctx context.Context, tokenHash, codeHash string, session NewSession, alert func(email string) Email) error

	BusinessCredentials(ctx context.Context, email string) (memberID, passwordHash string, found bool, err error)
	IsBusinessDevice(ctx context.Context, memberID, deviceHash string) (bool, error)
	CreateBusinessSession(ctx context.Context, memberID string, session NewSession) error
	BusinessSession(ctx context.Context, tokenHash string) (*BusinessIdentity, error)
	EndBusinessSession(ctx context.Context, tokenHash string) error
	BusinessPasswordHash(ctx context.Context, memberID string) (string, error)
	SetBusinessPassword(ctx context.Context, actor BusinessIdentity, passwordHash, keepTokenHash string, alert Email) error
	// StartPasswordReset does nothing when no one has this email.
	StartPasswordReset(ctx context.Context, email, tokenHash string, expiresAt time.Time, mail Email) error

	BusinessTeam(ctx context.Context, userID string) (entity.BusinessTeam, error)
	InviteToBusiness(ctx context.Context, actor BusinessIdentity, email string, role BusinessRole, tokenHash string, expiresAt time.Time, mail Email) error
	CancelBusinessInvite(ctx context.Context, actor BusinessIdentity, inviteID string) error
	BusinessInviteDetails(ctx context.Context, tokenHash string) (entity.InviteDetails, error)
	AcceptBusinessInvite(ctx context.Context, tokenHash, name, passwordHash string, session NewSession, passwordChanged func(email string) Email) error
	SetBusinessRole(ctx context.Context, actor BusinessIdentity, memberID string, role BusinessRole) error
	RemoveBusinessMember(ctx context.Context, actor BusinessIdentity, memberID string) error
	BusinessEvents(ctx context.Context, userID string) ([]entity.BusinessEvent, error)

	BusinessAPIKeys(ctx context.Context, userID string) ([]entity.BusinessAPIKey, error)
	CreateBusinessAPIKey(ctx context.Context, actor BusinessIdentity, name string, alert func(owner string) Email) (rawKey, id string, err error)
	RevokeBusinessAPIKey(ctx context.Context, actor BusinessIdentity, keyID string, alert func(owner, key string) Email) error
}

// BusinessService lets businesses sign up, sign in, and run their own team and
// keys. Tokens and codes are shown or sent once; only their hashes are kept.
type BusinessService struct {
	store  BusinessStore
	emails Emails
	// Compared against when an email is unknown, so both answers take as long.
	decoyHash []byte
}

func NewBusinessService(store BusinessStore, emails Emails) (*BusinessService, error) {
	decoy, err := bcrypt.GenerateFromPassword([]byte("nobody has this password"), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	return &BusinessService{store: store, emails: emails, decoyHash: decoy}, nil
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
	if n := utf8.RuneCountInString(name); !utf8.ValidString(name) || n == 0 || n > maxNameLength ||
		strings.ContainsFunc(name, unicode.IsControl) || strings.Contains(name, "://") { // names go into emails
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

// SignedIn is what the browser keeps. Device is empty if it already had one.
type SignedIn struct{ Token, Device string }

// SignInAnswer is either a session, or a request for the code just emailed.
type SignInAnswer struct {
	SignedIn
	CodeToken string
}

func newCode() (token, code string, keep NewCode, err error) {
	if token, err = randomToken(); err != nil {
		return "", "", NewCode{}, err
	}
	code, keep, err = codeFor(token)
	return token, code, keep, err
}

func codeFor(token string) (code string, keep NewCode, err error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", NewCode{}, err
	}
	code = fmt.Sprintf("%06d", n)
	return code, NewCode{TokenHash: sha256Hex(token), CodeHash: codeHash(token, code), ExpiresAt: time.Now().Add(businessCodeTTL)}, nil
}

// codeHash mixes in the browser's token, which is never stored, so that the six
// digits can't be found by trying them all against the database.
func codeHash(token, code string) string { return sha256Hex(token + ":" + code) }

// SignUp emails a code. The answer is the same whether or not the email already
// has an account; only its owner is told.
func (s *BusinessService) SignUp(ctx context.Context, businessName, name, email, password string) (codeToken string, err error) {
	if businessName, err = cleanName(businessName); err != nil {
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
	token, code, keep, err := newCode()
	if err != nil {
		return "", err
	}
	return token, s.store.StartSignUp(ctx, email, PendingSignUp{BusinessName: businessName, Name: name, PasswordHash: hash}, keep,
		s.emails.SignUpCode(email, code), s.emails.AlreadyRegistered(email))
}

// SignIn asks for an emailed code unless this device has given one before.
func (s *BusinessService) SignIn(ctx context.Context, email, password, device string) (SignInAnswer, error) {
	email, err := NormalizeEmail(email)
	if err != nil {
		return SignInAnswer{}, ErrInvalidCredentials
	}
	memberID, hash, found, err := s.store.BusinessCredentials(ctx, email)
	if err != nil {
		return SignInAnswer{}, err
	}
	if !found {
		_ = bcrypt.CompareHashAndPassword(s.decoyHash, []byte(password))
		return SignInAnswer{}, ErrInvalidCredentials
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return SignInAnswer{}, ErrInvalidCredentials
	}
	if device != "" {
		known, err := s.store.IsBusinessDevice(ctx, memberID, sha256Hex(device))
		if err != nil {
			return SignInAnswer{}, err
		}
		if known {
			in, keep, err := newSession(false)
			if err != nil {
				return SignInAnswer{}, err
			}
			return SignInAnswer{SignedIn: in}, s.store.CreateBusinessSession(ctx, memberID, keep)
		}
	}
	token, code, keep, err := newCode()
	if err != nil {
		return SignInAnswer{}, err
	}
	return SignInAnswer{CodeToken: token}, s.store.StartSignIn(ctx, memberID, email, keep, s.emails.SignInCode(email, code))
}

func (s *BusinessService) ResendCode(ctx context.Context, codeToken string) error {
	code, keep, err := codeFor(codeToken)
	if err != nil {
		return err
	}
	return s.store.ReplaceBusinessCode(ctx, keep, func(purpose, email string) Email {
		switch purpose {
		case CodeForSignIn:
			return s.emails.SignInCode(email, code)
		case CodeForSignUp:
			return s.emails.SignUpCode(email, code)
		default:
			return s.emails.AlreadyRegistered(email)
		}
	})
}

// ConfirmCode finishes a sign-up or sign-in, and remembers the device.
func (s *BusinessService) ConfirmCode(ctx context.Context, codeToken, code string) (SignedIn, error) {
	in, keep, err := newSession(true)
	if err != nil {
		return SignedIn{}, err
	}
	code = strings.Join(strings.Fields(code), "")
	err = s.store.ConfirmBusinessCode(ctx, sha256Hex(codeToken), codeHash(codeToken, code), keep, func(email string) Email {
		return s.emails.NewSignIn(email, time.Now())
	})
	if err != nil {
		return SignedIn{}, err
	}
	return in, nil
}

func newSession(withDevice bool) (SignedIn, NewSession, error) {
	token, err := randomToken()
	if err != nil {
		return SignedIn{}, NewSession{}, err
	}
	in := SignedIn{Token: "inlet_session_" + token}
	keep := NewSession{TokenHash: sha256Hex(in.Token), ExpiresAt: time.Now().Add(businessSessionTTL)}
	if withDevice {
		if in.Device, err = randomToken(); err != nil {
			return SignedIn{}, NewSession{}, err
		}
		keep.DeviceHash, keep.DeviceExpires = sha256Hex(in.Device), time.Now().Add(businessDeviceTTL)
	}
	return in, keep, nil
}

// ForgotPassword emails a link if the email has an account, and never says
// whether it did.
func (s *BusinessService) ForgotPassword(ctx context.Context, email string) error {
	email, err := NormalizeEmail(email)
	if err != nil {
		return err
	}
	token, err := randomToken()
	if err != nil {
		return err
	}
	return s.store.StartPasswordReset(ctx, email, sha256Hex(token), time.Now().Add(passwordResetTTL), s.emails.PasswordReset(email, token))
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
	return s.store.SetBusinessPassword(ctx, who, nextHash, sha256Hex(token), s.emails.PasswordChanged(who.Email))
}

// Events are the business's latest 100.
func (s *BusinessService) Events(ctx context.Context, who BusinessIdentity) ([]entity.BusinessEvent, error) {
	return s.store.BusinessEvents(ctx, who.UserID)
}

func (s *BusinessService) Team(ctx context.Context, who BusinessIdentity) (entity.BusinessTeam, error) {
	return s.store.BusinessTeam(ctx, who.UserID)
}

// NewInviteToken makes the secret in an invite link, and what to store of it.
func NewInviteToken() (token, hash string, expiresAt time.Time, err error) {
	token, err = randomToken()
	return token, sha256Hex(token), time.Now().Add(businessInviteTTL), err
}

// Invite emails a link that adds someone to the team.
func (s *BusinessService) Invite(ctx context.Context, who BusinessIdentity, email string, role BusinessRole) error {
	email, err := NormalizeEmail(email)
	if err != nil {
		return err
	}
	if !role.Valid() {
		return ErrInvalidRole
	}
	token, hash, expiresAt, err := NewInviteToken()
	if err != nil {
		return err
	}
	return s.store.InviteToBusiness(ctx, who, email, role, hash, expiresAt, s.emails.Invite(email, token, who, role))
}

func (s *BusinessService) CancelInvite(ctx context.Context, who BusinessIdentity, inviteID string) error {
	return s.store.CancelBusinessInvite(ctx, who, inviteID)
}

func (s *BusinessService) InviteDetails(ctx context.Context, token string) (entity.InviteDetails, error) {
	return s.store.BusinessInviteDetails(ctx, sha256Hex(token))
}

// AcceptInvite uses a link from an email, which also proves the email is theirs.
func (s *BusinessService) AcceptInvite(ctx context.Context, token, name, password string) (SignedIn, error) {
	details, err := s.InviteDetails(ctx, token)
	if err != nil {
		return SignedIn{}, err
	}
	if !details.IsMember {
		if name, err = cleanName(name); err != nil {
			return SignedIn{}, err
		}
	}
	hash, err := newPasswordHash(password)
	if err != nil {
		return SignedIn{}, err
	}
	in, keep, err := newSession(true)
	if err != nil {
		return SignedIn{}, err
	}
	if err := s.store.AcceptBusinessInvite(ctx, sha256Hex(token), name, hash, keep, s.emails.PasswordChanged); err != nil {
		return SignedIn{}, err
	}
	return in, nil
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
	return s.store.CreateBusinessAPIKey(ctx, who, name, func(owner string) Email {
		return s.emails.KeyChanged(owner, "created", name, who)
	})
}

func (s *BusinessService) RevokeAPIKey(ctx context.Context, who BusinessIdentity, keyID string) error {
	return s.store.RevokeBusinessAPIKey(ctx, who, keyID, func(owner, key string) Email {
		return s.emails.KeyChanged(owner, "revoked", key, who)
	})
}
