package tenant

import (
	"fmt"
	"regexp"
	"strings"

	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/util/validation"
)

// nameRE mirrors the Kubernetes RFC 1123 label/namespace naming rule:
// lowercase alphanumeric characters or '-', starting and ending with an
// alphanumeric character, 63 characters or fewer.
var nameRE = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$`)

// Validate checks that a Spec is well-formed enough to render into
// Kubernetes objects. It does not contact a cluster.
func Validate(s Spec) error {
	if !nameRE.MatchString(s.Name) {
		return fmt.Errorf("invalid tenant name %q: must match %s (lowercase alphanumeric and '-', max 63 chars)", s.Name, nameRE.String())
	}

	if err := validateQuantity("quota.cpuRequest", s.Quota.CPURequest); err != nil {
		return err
	}
	if err := validateQuantity("quota.memoryRequest", s.Quota.MemoryRequest); err != nil {
		return err
	}
	if err := validateQuantity("quota.cpuLimit", s.Quota.CPULimit); err != nil {
		return err
	}
	if err := validateQuantity("quota.memoryLimit", s.Quota.MemoryLimit); err != nil {
		return err
	}
	if err := validateQuantity("quota.maxPods", s.Quota.MaxPods); err != nil {
		return err
	}
	if err := validateIntegerQuantity("quota.maxPods", s.Quota.MaxPods); err != nil {
		return err
	}

	if err := validateQuantity("limitRange.defaultCPURequest", s.LimitRange.DefaultCPURequest); err != nil {
		return err
	}
	if err := validateQuantity("limitRange.defaultMemoryRequest", s.LimitRange.DefaultMemoryRequest); err != nil {
		return err
	}
	if err := validateQuantity("limitRange.defaultCPULimit", s.LimitRange.DefaultCPULimit); err != nil {
		return err
	}
	if err := validateQuantity("limitRange.defaultMemoryLimit", s.LimitRange.DefaultMemoryLimit); err != nil {
		return err
	}
	if err := validateRequestNotAboveLimit("limitRange.defaultCPURequest", s.LimitRange.DefaultCPURequest, "limitRange.defaultCPULimit", s.LimitRange.DefaultCPULimit); err != nil {
		return err
	}
	if err := validateRequestNotAboveLimit("limitRange.defaultMemoryRequest", s.LimitRange.DefaultMemoryRequest, "limitRange.defaultMemoryLimit", s.LimitRange.DefaultMemoryLimit); err != nil {
		return err
	}

	for _, ns := range s.AllowedNamespaces {
		if !nameRE.MatchString(ns) {
			return fmt.Errorf("invalid entry %q in allowedNamespaces: must match %s (lowercase alphanumeric and '-', max 63 chars)", ns, nameRE.String())
		}
	}

	switch s.PodSecurityLevel {
	case "", PodSecurityPrivileged, PodSecurityBaseline, PodSecurityRestricted:
	default:
		return fmt.Errorf("invalid podSecurityLevel %q: must be one of privileged, baseline, restricted, or empty to disable", s.PodSecurityLevel)
	}

	switch s.AdminSubject.Kind {
	case SubjectKindUser, SubjectKindGroup, SubjectKindServiceAccount:
	default:
		return fmt.Errorf("invalid admin subject kind %q: must be one of User, Group, ServiceAccount", s.AdminSubject.Kind)
	}
	if s.AdminSubject.Name == "" {
		return fmt.Errorf("admin subject name must not be empty")
	}
	if s.AdminSubject.Kind == SubjectKindServiceAccount {
		if s.AdminSubject.Namespace == "" {
			return fmt.Errorf("admin subject namespace is required when kind is ServiceAccount")
		}
		if errs := validation.IsDNS1123Subdomain(s.AdminSubject.Name); len(errs) > 0 {
			return fmt.Errorf("invalid admin subject name %q: %s", s.AdminSubject.Name, strings.Join(errs, "; "))
		}
	}

	return nil
}

func validateQuantity(field, value string) error {
	if value == "" {
		return fmt.Errorf("%s must not be empty", field)
	}
	q, err := resource.ParseQuantity(value)
	if err != nil {
		return fmt.Errorf("%s: invalid quantity %q: %w", field, value, err)
	}
	if q.Sign() < 0 {
		return fmt.Errorf("%s: invalid quantity %q: must not be negative", field, value)
	}
	return nil
}

// validateIntegerQuantity rejects fractional values such as "20.5" (stored
// as "20500m"). The API server only enforces this for pods quota hard limits
// at apply time, after the Namespace already exists, so it must be checked
// here instead.
func validateIntegerQuantity(field, value string) error {
	q, err := resource.ParseQuantity(value)
	if err != nil {
		return fmt.Errorf("%s: invalid quantity %q: %w", field, value, err)
	}
	if q.MilliValue()%1000 != 0 {
		return fmt.Errorf("%s: invalid quantity %q: must be a whole number", field, value)
	}
	return nil
}

// validateRequestNotAboveLimit mirrors the Kubernetes API server's own check
// that a LimitRange's default request must not exceed its matching default
// limit for the same resource, so the failure surfaces in Validate() instead
// of at apply time after the Namespace and ResourceQuota already exist.
func validateRequestNotAboveLimit(requestField, requestValue, limitField, limitValue string) error {
	req, err := resource.ParseQuantity(requestValue)
	if err != nil {
		return fmt.Errorf("%s: invalid quantity %q: %w", requestField, requestValue, err)
	}
	limit, err := resource.ParseQuantity(limitValue)
	if err != nil {
		return fmt.Errorf("%s: invalid quantity %q: %w", limitField, limitValue, err)
	}
	if req.Cmp(limit) > 0 {
		return fmt.Errorf("%s: default request value %s is greater than %s value %s", requestField, requestValue, limitField, limitValue)
	}
	return nil
}
