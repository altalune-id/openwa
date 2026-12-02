package org

import (
	"context"

	"github.com/google/uuid"
)

// Store persists Org aggregates and their memberships.
type Store interface {
	Save(ctx context.Context, o *Org) error
	BySlug(ctx context.Context, slug string) (*Org, error)
	SystemOrg(ctx context.Context) (*Org, error)
	ByID(ctx context.Context, id uuid.UUID) (*Org, error)
	List(ctx context.Context, userID uuid.UUID) ([]*Org, error)
	// CountCreatedBy counts the non-system orgs userID created, across every tenant.
	CountCreatedBy(ctx context.Context, userID uuid.UUID) (int64, error)
	// IsStaff reports whether userID holds the owner or admin role in the system org.
	IsStaff(ctx context.Context, userID uuid.UUID) (bool, error)

	SaveMembership(ctx context.Context, m *Membership) error
	MembershipOf(ctx context.Context, orgID, userID uuid.UUID) (*Membership, error)
	// CreatorStanding reads userID's role in orgID and whether they are suspended in one query; an unknown user or a non-member is a zero Standing.
	CreatorStanding(ctx context.Context, orgID, userID uuid.UUID) (Standing, error)
	ListMembers(ctx context.Context, orgID uuid.UUID) ([]*Membership, error)
	ListMemberProfiles(ctx context.Context, orgID uuid.UUID) ([]*MemberProfile, error)
	RemoveMember(ctx context.Context, orgID, userID uuid.UUID) error
}

// Standing is a person's membership in one org together with their suspension.
type Standing struct {
	Member    bool
	Role      Role
	Suspended bool
}
