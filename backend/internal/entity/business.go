package entity

import "time"

// BusinessMember is one person who can sign in to a business's dashboard.
type BusinessMember struct {
	ID          string     `json:"id"`
	Email       string     `json:"email"`
	Name        string     `json:"name"`
	Role        string     `json:"role"`
	LastLoginAt *time.Time `json:"last_login_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

// BusinessInvite is a link that has not been used yet.
type BusinessInvite struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	ExpiresAt time.Time `json:"expires_at"`
}

// BusinessTeam is everyone in a business, and everyone invited to it.
type BusinessTeam struct {
	Members []BusinessMember `json:"members"`
	Invites []BusinessInvite `json:"invites"`
}

// InviteDetails is what someone holding an invite link sees before using it.
type InviteDetails struct {
	BusinessName string `json:"business_name"`
	Email        string `json:"email"`
	Role         string `json:"role"`
	// IsMember means the link sets a new password for someone already in the team.
	IsMember bool `json:"is_member"`
}

// BusinessAPIKey never includes the key itself, only its last characters.
type BusinessAPIKey struct {
	ID          string    `json:"id"`
	Name        *string   `json:"name"`
	Hint        *string   `json:"hint"`
	Environment string    `json:"environment"`
	Active      bool      `json:"active"`
	CreatedBy   *string   `json:"created_by"`
	CreatedAt   time.Time `json:"created_at"`
}

// BusinessEvent is one thing a person did in their business.
type BusinessEvent struct {
	ID         string    `json:"id"`
	ActorName  string    `json:"actor_name"`
	ActorEmail string    `json:"actor_email"`
	Action     string    `json:"action"`
	Detail     string    `json:"detail"`
	CreatedAt  time.Time `json:"created_at"`
}
