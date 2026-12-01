package tenant

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"

	apperrorv1 "altalune.id/openwa/gen/go/apperror/v1"
	"altalune.id/openwa/internal/apperror"
)

// MissingError signals that the tenant Context is absent from ctx.
type MissingError struct{}

func (*MissingError) Error() string { return "tenant: missing context" }

// ToAppError maps MissingError to the canonical Unauthenticated envelope.
func (*MissingError) ToAppError() *apperror.AppError {
	return apperror.New(
		apperror.CodeTenantMissing,
		"Tenant context missing",
		codes.Unauthenticated,
		&apperrorv1.ErrorDetail{Code: apperror.CodeTenantMissing},
	)
}

// UnscopedError signals that ctx carries a tenant Context whose OrgID is the zero uuid.
type UnscopedError struct{}

func (*UnscopedError) Error() string { return "tenant: context names no org" }

// ToAppError maps UnscopedError to the canonical Unauthenticated envelope.
func (*UnscopedError) ToAppError() *apperror.AppError {
	return apperror.New(
		apperror.CodeTenantMissing,
		"Tenant context names no org",
		codes.Unauthenticated,
		&apperrorv1.ErrorDetail{Code: apperror.CodeTenantMissing},
	)
}

// IsUnscopedError reports whether err's tree contains an *UnscopedError.
func IsUnscopedError(err error) bool {
	_, ok := errors.AsType[*UnscopedError](err)
	return ok
}

// IsMissingError reports whether err's tree contains a *MissingError.
func IsMissingError(err error) bool {
	_, ok := errors.AsType[*MissingError](err)
	return ok
}

// ReadOnlyError refuses a change attempted during a read-only staff support visit.
type ReadOnlyError struct{}

func (*ReadOnlyError) Error() string { return "tenant: support visits are read-only" }

// ToAppError maps ReadOnlyError to SUP004 PermissionDenied.
func (*ReadOnlyError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeSupportReadOnly, "This is a read-only support visit. Nothing can be changed.", codes.PermissionDenied,
		&apperrorv1.ErrorDetail{Code: apperror.CodeSupportReadOnly})
}

// IsReadOnlyError reports whether err's tree contains a *ReadOnlyError.
func IsReadOnlyError(err error) bool {
	_, ok := errors.AsType[*ReadOnlyError](err)
	return ok
}

// SupportReasonRequiredError refuses a support visit opened without a reason.
type SupportReasonRequiredError struct{}

func (*SupportReasonRequiredError) Error() string { return "tenant: a support visit needs a reason" }

// IsSupportReasonRequiredError reports whether err's tree contains a *SupportReasonRequiredError.
func IsSupportReasonRequiredError(err error) bool {
	_, ok := errors.AsType[*SupportReasonRequiredError](err)
	return ok
}

// ToAppError maps SupportReasonRequiredError to SUP001 InvalidArgument.
func (*SupportReasonRequiredError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeSupportReasonRequired, "Give a reason for the support visit.", codes.InvalidArgument,
		&apperrorv1.ErrorDetail{Code: apperror.CodeSupportReasonRequired})
}

// RefuseInVisit returns *ReadOnlyError during a support visit, for writes that reach outside the tenant transaction.
func RefuseInVisit(ctx context.Context) error {
	if SupportVisit(ctx) {
		return &ReadOnlyError{}
	}
	return nil
}
