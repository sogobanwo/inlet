package http

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/jes-labs/inlet/internal/entity"
	"github.com/jes-labs/inlet/internal/usecase"
)

// Business is sign-up, sign-in, and each business's own team and keys.
// *usecase.BusinessService is the real one.
type Business interface {
	SignUp(ctx context.Context, businessName, name, email, password string) (codeToken string, err error)
	SignIn(ctx context.Context, email, password, device string) (usecase.SignInAnswer, error)
	ConfirmCode(ctx context.Context, codeToken, code string) (usecase.SignedIn, error)
	ResendCode(ctx context.Context, codeToken string) error
	ForgotPassword(ctx context.Context, email string) error
	Session(ctx context.Context, token string) (*usecase.BusinessIdentity, error)
	SignOut(ctx context.Context, token string) error
	ChangePassword(ctx context.Context, who usecase.BusinessIdentity, token, current, next string) error

	Team(ctx context.Context, who usecase.BusinessIdentity) (entity.BusinessTeam, error)
	Invite(ctx context.Context, who usecase.BusinessIdentity, email string, role usecase.BusinessRole) error
	CancelInvite(ctx context.Context, who usecase.BusinessIdentity, inviteID string) error
	InviteDetails(ctx context.Context, token string) (entity.InviteDetails, error)
	AcceptInvite(ctx context.Context, token, name, password string) (usecase.SignedIn, error)
	SetRole(ctx context.Context, who usecase.BusinessIdentity, memberID string, role usecase.BusinessRole) error
	RemoveMember(ctx context.Context, who usecase.BusinessIdentity, memberID string) error
	Events(ctx context.Context, who usecase.BusinessIdentity) ([]entity.BusinessEvent, error)

	APIKeys(ctx context.Context, who usecase.BusinessIdentity) ([]entity.BusinessAPIKey, error)
	CreateAPIKey(ctx context.Context, who usecase.BusinessIdentity, name string) (rawKey, id string, err error)
	RevokeAPIKey(ctx context.Context, who usecase.BusinessIdentity, keyID string) error
}

// attempts counts tries per key in a fixed window, in memory.
type attempts struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	seen   map[string]*attemptWindow
}

type attemptWindow struct {
	start time.Time
	count int
}

func newAttempts(limit int, window time.Duration) *attempts {
	return &attempts{max: limit, window: window, seen: map[string]*attemptWindow{}}
}

func (a *attempts) allow(key string) bool {
	now := time.Now()
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.seen) > 10_000 {
		for k, w := range a.seen {
			if now.Sub(w.start) > a.window {
				delete(a.seen, k)
			}
		}
	}
	w := a.seen[key]
	if w == nil || now.Sub(w.start) > a.window {
		w = &attemptWindow{start: now}
		a.seen[key] = w
	}
	w.count++
	return w.count <= a.max
}

// businessHandlers serves /business. The proxy only exposes /v1, so these are
// reached through the dashboard's server, never directly from outside.
type businessHandlers struct {
	svc Business

	signUpsByIP, signUps        *attempts
	signInsByIP, signInsByEmail *attempts
	signInsByEmailIP, linksByIP *attempts
	passwordChanges, codesByIP  *attempts
	forgotsByIP, forgots        *attempts
	forgotsByEmail, invites     *attempts
}

func newBusinessHandlers(svc Business) *businessHandlers {
	return &businessHandlers{
		svc:         svc,
		signUpsByIP: newAttempts(10, time.Hour),
		signUps:     newAttempts(300, time.Hour),
		signInsByIP: newAttempts(60, 15*time.Minute),
		// Two limits, so that guessing from elsewhere doesn't quickly lock out
		// the person whose email it is.
		signInsByEmailIP: newAttempts(10, 15*time.Minute),
		signInsByEmail:   newAttempts(100, 15*time.Minute),
		linksByIP:        newAttempts(60, 15*time.Minute),
		passwordChanges:  newAttempts(10, 15*time.Minute),
		codesByIP:        newAttempts(60, 15*time.Minute),
		forgotsByIP:      newAttempts(10, time.Hour),
		forgots:          newAttempts(300, time.Hour),
		forgotsByEmail:   newAttempts(3, time.Hour),
		invites:          newAttempts(30, time.Hour), // per business
	}
}

func (b *businessHandlers) register(r *gin.Engine) {
	g := r.Group("/business")
	g.POST("/signup", b.signUp)
	g.POST("/signin", b.signIn)
	g.POST("/code", b.confirmCode)
	g.POST("/code/resend", b.resendCode)
	g.POST("/forgot", b.forgotPassword)
	g.POST("/invite", b.inviteDetails)
	g.POST("/invite/accept", b.acceptInvite)

	in := g.Group("", b.requireSession)
	in.GET("/me", b.me)
	in.POST("/signout", b.signOut)
	in.POST("/password", b.changePassword)
	in.GET("/team", b.team)
	in.GET("/activity", b.activity)
	in.GET("/api-keys", b.listKeys)

	// The store checks roles again inside each change.
	write := in.Group("", requireBusinessRole(usecase.BusinessOwner, usecase.BusinessDeveloper))
	write.POST("/api-keys", b.createKey)
	write.DELETE("/api-keys/:id", b.revokeKey)

	owner := in.Group("", requireBusinessRole(usecase.BusinessOwner))
	owner.POST("/invites", b.invite)
	owner.DELETE("/invites/:id", b.cancelInvite)
	owner.POST("/members/:id/role", b.setRole)
	owner.DELETE("/members/:id", b.removeMember)
}

const (
	businessIdentityKey = "business_identity"
	businessTokenKey    = "business_token"
)

func (b *businessHandlers) requireSession(c *gin.Context) {
	token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
	if !ok || token == "" {
		respond(c, http.StatusUnauthorized, errorResponse{Error: "missing bearer token"})
		c.Abort()
		return
	}
	who, err := b.svc.Session(c.Request.Context(), token)
	if err != nil {
		_ = c.Error(err)
		respond(c, http.StatusInternalServerError, errorResponse{Error: "session lookup failed"})
		c.Abort()
		return
	}
	if who == nil {
		respond(c, http.StatusUnauthorized, errorResponse{Error: "Your session has ended. Sign in again."})
		c.Abort()
		return
	}
	c.Set(businessIdentityKey, *who)
	c.Set(businessTokenKey, token)
}

func businessIdentity(c *gin.Context) usecase.BusinessIdentity {
	who, _ := c.MustGet(businessIdentityKey).(usecase.BusinessIdentity)
	return who
}

func requireBusinessRole(roles ...usecase.BusinessRole) gin.HandlerFunc {
	return func(c *gin.Context) {
		role := businessIdentity(c).Role
		for _, r := range roles {
			if r == role {
				return
			}
		}
		respond(c, http.StatusForbidden, errorResponse{Error: "Your role doesn't allow this. Ask an owner of your business."})
		c.Abort()
	}
}

// visitorIP is set by the dashboard's server, the only caller of /business.
func visitorIP(c *gin.Context) string {
	if ip := c.GetHeader("X-Inlet-Visitor-IP"); ip != "" {
		return ip
	}
	return c.RemoteIP()
}

func tooMany(c *gin.Context) {
	respond(c, http.StatusTooManyRequests, errorResponse{Error: "Too many tries. Wait a few minutes, then try again."})
}

// readBody answers 400 itself when the body isn't valid.
func readBody(c *gin.Context, into any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
	if err := c.ShouldBindJSON(into); err != nil {
		respond(c, http.StatusBadRequest, errorResponse{Error: "invalid request body"})
		return false
	}
	return true
}

func sentence(err error) string {
	s := err.Error()
	return strings.ToUpper(s[:1]) + s[1:] + "."
}

func (b *businessHandlers) fail(c *gin.Context, err error) {
	for _, e := range []error{
		usecase.ErrInvalidEmail, usecase.ErrInvalidName, usecase.ErrWeakPassword, usecase.ErrInvalidRole,
		usecase.ErrWrongPassword, usecase.ErrChangingYourself, usecase.ErrTeamFull, usecase.ErrTooManyKeys,
		usecase.ErrAlreadyInTeam,
	} {
		if errors.Is(err, e) {
			respond(c, http.StatusBadRequest, errorResponse{Error: sentence(e)})
			return
		}
	}
	switch {
	case errors.Is(err, usecase.ErrInvalidCredentials):
		respond(c, http.StatusUnauthorized, errorResponse{Error: "That email and password don't match an account."})
	case errors.Is(err, usecase.ErrDuplicateEmail):
		respond(c, http.StatusConflict, errorResponse{Error: "This email already has an Inlet account."})
	case errors.Is(err, usecase.ErrInviteNotFound):
		respond(c, http.StatusNotFound, errorResponse{Error: "This link has expired or was already used. Ask for a new one."})
	case errors.Is(err, usecase.ErrWrongCode):
		respond(c, http.StatusBadRequest, errorResponse{Error: "That code isn't right. Check the newest email from us."})
	case errors.Is(err, usecase.ErrCodeEnded):
		respond(c, http.StatusGone, errorResponse{Error: "This code has expired or was tried too often. Go back and start again."})
	case errors.Is(err, usecase.ErrCodeTooSoon):
		respond(c, http.StatusTooManyRequests, errorResponse{Error: "Wait 30 seconds before asking for another code."})
	case errors.Is(err, usecase.ErrTooManyCodes):
		respond(c, http.StatusTooManyRequests, errorResponse{Error: "We've sent too many codes to this email. Try again in an hour."})
	case errors.Is(err, usecase.ErrNotFound):
		respond(c, http.StatusNotFound, errorResponse{Error: "This was already removed. Refresh the page."})
	case errors.Is(err, usecase.ErrForbidden):
		respond(c, http.StatusForbidden, errorResponse{Error: "Your role doesn't allow this. Ask an owner of your business."})
	default:
		_ = c.Error(err)
		respond(c, http.StatusInternalServerError, errorResponse{Error: "Something went wrong. Try again."})
	}
}

func (b *businessHandlers) signedIn(c *gin.Context, in usecase.SignedIn, err error) {
	if err != nil {
		b.fail(c, err)
		return
	}
	respond(c, http.StatusOK, gin.H{"token": in.Token, "device": in.Device})
}

func (b *businessHandlers) done(c *gin.Context, err error) {
	if err != nil {
		b.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (b *businessHandlers) signUp(c *gin.Context) {
	var req struct {
		BusinessName string `json:"business_name"`
		Name         string `json:"name"`
		Email        string `json:"email"`
		Password     string `json:"password"`
	}
	if !readBody(c, &req) {
		return
	}
	if !b.signUpsByIP.allow(visitorIP(c)) || !b.signUps.allow("") {
		tooMany(c)
		return
	}
	token, err := b.svc.SignUp(c.Request.Context(), req.BusinessName, req.Name, req.Email, req.Password)
	if err != nil {
		b.fail(c, err)
		return
	}
	respond(c, http.StatusAccepted, gin.H{"code_token": token})
}

func (b *businessHandlers) confirmCode(c *gin.Context) {
	var req struct {
		Token string `json:"token"`
		Code  string `json:"code"`
	}
	if !readBody(c, &req) {
		return
	}
	if !b.codesByIP.allow(visitorIP(c)) {
		tooMany(c)
		return
	}
	in, err := b.svc.ConfirmCode(c.Request.Context(), req.Token, req.Code)
	b.signedIn(c, in, err)
}

func (b *businessHandlers) resendCode(c *gin.Context) {
	var req struct {
		Token string `json:"token"`
	}
	if !readBody(c, &req) {
		return
	}
	if !b.codesByIP.allow(visitorIP(c)) {
		tooMany(c)
		return
	}
	b.done(c, b.svc.ResendCode(c.Request.Context(), req.Token))
}

func (b *businessHandlers) forgotPassword(c *gin.Context) {
	var req struct {
		Email string `json:"email"`
	}
	if !readBody(c, &req) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if !b.forgotsByIP.allow(visitorIP(c)) || !b.forgotsByEmail.allow(email) || !b.forgots.allow("") {
		tooMany(c)
		return
	}
	b.done(c, b.svc.ForgotPassword(c.Request.Context(), email))
}

func (b *businessHandlers) signIn(c *gin.Context) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Device   string `json:"device"`
	}
	if !readBody(c, &req) {
		return
	}
	ip := visitorIP(c)
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if !b.signInsByIP.allow(ip) || !b.signInsByEmailIP.allow(email+" "+ip) || !b.signInsByEmail.allow(email) {
		tooMany(c)
		return
	}
	answer, err := b.svc.SignIn(c.Request.Context(), req.Email, req.Password, req.Device)
	if err == nil && answer.CodeToken != "" {
		respond(c, http.StatusAccepted, gin.H{"code_token": answer.CodeToken})
		return
	}
	b.signedIn(c, answer.SignedIn, err)
}

func (b *businessHandlers) inviteDetails(c *gin.Context) {
	var req struct {
		Token string `json:"token"`
	}
	if !readBody(c, &req) {
		return
	}
	if !b.linksByIP.allow(visitorIP(c)) {
		tooMany(c)
		return
	}
	details, err := b.svc.InviteDetails(c.Request.Context(), req.Token)
	if err != nil {
		b.fail(c, err)
		return
	}
	respond(c, http.StatusOK, details)
}

func (b *businessHandlers) acceptInvite(c *gin.Context) {
	var req struct {
		Token    string `json:"token"`
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if !readBody(c, &req) {
		return
	}
	if !b.linksByIP.allow(visitorIP(c)) {
		tooMany(c)
		return
	}
	in, err := b.svc.AcceptInvite(c.Request.Context(), req.Token, req.Name, req.Password)
	b.signedIn(c, in, err)
}

func (b *businessHandlers) me(c *gin.Context) {
	respond(c, http.StatusOK, businessIdentity(c))
}

func (b *businessHandlers) signOut(c *gin.Context) {
	b.done(c, b.svc.SignOut(c.Request.Context(), c.GetString(businessTokenKey)))
}

func (b *businessHandlers) changePassword(c *gin.Context) {
	var req struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if !readBody(c, &req) {
		return
	}
	who := businessIdentity(c)
	if !b.passwordChanges.allow(who.MemberID) {
		tooMany(c)
		return
	}
	b.done(c, b.svc.ChangePassword(c.Request.Context(), who, c.GetString(businessTokenKey), req.Current, req.New))
}

func (b *businessHandlers) team(c *gin.Context) {
	team, err := b.svc.Team(c.Request.Context(), businessIdentity(c))
	if err != nil {
		b.fail(c, err)
		return
	}
	respond(c, http.StatusOK, team)
}

func (b *businessHandlers) invite(c *gin.Context) {
	var req struct {
		Email string               `json:"email"`
		Role  usecase.BusinessRole `json:"role"`
	}
	if !readBody(c, &req) {
		return
	}
	who := businessIdentity(c)
	if !b.invites.allow(who.UserID) {
		tooMany(c)
		return
	}
	b.done(c, b.svc.Invite(c.Request.Context(), who, req.Email, req.Role))
}

func (b *businessHandlers) activity(c *gin.Context) {
	events, err := b.svc.Events(c.Request.Context(), businessIdentity(c))
	if err != nil {
		b.fail(c, err)
		return
	}
	respond(c, http.StatusOK, gin.H{"data": events})
}

func (b *businessHandlers) cancelInvite(c *gin.Context) {
	b.done(c, b.svc.CancelInvite(c.Request.Context(), businessIdentity(c), c.Param("id")))
}

func (b *businessHandlers) setRole(c *gin.Context) {
	var req struct {
		Role usecase.BusinessRole `json:"role"`
	}
	if !readBody(c, &req) {
		return
	}
	b.done(c, b.svc.SetRole(c.Request.Context(), businessIdentity(c), c.Param("id"), req.Role))
}

func (b *businessHandlers) removeMember(c *gin.Context) {
	b.done(c, b.svc.RemoveMember(c.Request.Context(), businessIdentity(c), c.Param("id")))
}

func (b *businessHandlers) listKeys(c *gin.Context) {
	keys, err := b.svc.APIKeys(c.Request.Context(), businessIdentity(c))
	if err != nil {
		b.fail(c, err)
		return
	}
	respond(c, http.StatusOK, gin.H{"data": keys})
}

func (b *businessHandlers) createKey(c *gin.Context) {
	var req struct {
		Name string `json:"name"`
	}
	if !readBody(c, &req) {
		return
	}
	key, id, err := b.svc.CreateAPIKey(c.Request.Context(), businessIdentity(c), req.Name)
	if err != nil {
		b.fail(c, err)
		return
	}
	respond(c, http.StatusCreated, apiKeyResponse{ID: id, Key: key})
}

func (b *businessHandlers) revokeKey(c *gin.Context) {
	b.done(c, b.svc.RevokeAPIKey(c.Request.Context(), businessIdentity(c), c.Param("id")))
}
