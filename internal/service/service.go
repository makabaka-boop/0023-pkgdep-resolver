package service

import (
	"context"
	"time"

	"github.com/example/pkgdep/internal/config"
	"github.com/example/pkgdep/internal/errcode"
	"github.com/example/pkgdep/internal/model"
	"github.com/example/pkgdep/internal/store"
)

// Service orchestrates business operations over the store.
type Service struct {
	store *store.Store
	locks *keyedLock
	cfg   Options
}

// Options carries tunable behavior for the service.
type Options struct {
	ResolutionTimeout time.Duration
	RetryMaxAttempts  int
	RetryBackoff      time.Duration
}

// New creates a Service with default options.
func New(s *store.Store) *Service {
	return NewWithOptions(s, Options{
		ResolutionTimeout: 30 * time.Second,
		RetryMaxAttempts:  3,
		RetryBackoff:      2 * time.Second,
	})
}

// NewFromConfig creates a Service from a parsed configuration.
func NewFromConfig(s *store.Store, cfg config.Config) *Service {
	return NewWithOptions(s, Options{
		ResolutionTimeout: cfg.ResolutionTimeout,
		RetryMaxAttempts:  cfg.RetryMaxAttempts,
		RetryBackoff:      cfg.RetryBackoff,
	})
}

// NewWithOptions creates a Service with explicit options.
func NewWithOptions(s *store.Store, o Options) *Service {
	return &Service{store: s, locks: newKeyedLock(), cfg: o}
}

// Store exposes the underlying store where needed.
func (s *Service) Store() *store.Store { return s.store }

// Options returns the service configuration.
func (s *Service) Options() Options { return s.cfg }

// CreatePackage records a new package.
func (s *Service) CreatePackage(ctx context.Context, name string) (*model.Package, error) {
	pkg, err := s.store.CreatePackage(ctx, name)
	if err != nil {
		if store.IsUniqueViolation(err) {
			return nil, errcode.New(errcode.Conflict, "package name already exists: "+name)
		}
		return nil, err
	}
	return pkg, nil
}

// CreateVersion records a version and its dependencies for a package.
func (s *Service) CreateVersion(ctx context.Context, name, version string, deps []DepInput) (*model.PackageVersion, error) {
	pkg, err := s.store.GetPackageByName(ctx, name)
	if err != nil {
		return nil, errcode.New(errcode.NotFound, "package not found: "+name)
	}
	edges := make([]model.DependencyEdge, 0, len(deps))
	for _, d := range deps {
		target, err := s.store.GetPackageByName(ctx, d.To)
		if err != nil {
			return nil, errcode.New(errcode.NotFound, "dependency target not found: "+d.To)
		}
		if target.ID == pkg.ID {
			return nil, errcode.New(errcode.Conflict, "self-dependency is not allowed")
		}
		edges = append(edges, model.DependencyEdge{
			ToPackageID: target.ID,
			Constraint:  d.Constraint,
			Optional:    d.Optional,
		})
	}
	// Persist the version and its dependency edges in a single transaction so
	// that a successful publish (201) guarantees the version and its full
	// dependency set (target package, constraint and optional flag) are
	// durably readable. Edges cannot be persisted after the request returns,
	// because the request context is cancelled once the response is written.
	pv, err := s.store.CreateVersion(ctx, pkg.ID, version, edges)
	if err != nil {
		if store.IsUniqueViolation(err) {
			return nil, errcode.New(errcode.Conflict, "version already exists: "+name+"@"+version)
		}
		return nil, err
	}
	return pv, nil
}

// DepInput is an incoming dependency declaration.
type DepInput struct {
	To         string `json:"to"`
	Constraint string `json:"constraint"`
	Optional   bool   `json:"optional"`
}

// CreateConflict records a conflict rule.
func (s *Service) CreateConflict(ctx context.Context, a, b, reason string) (*model.ConflictRule, error) {
	if a == b {
		return nil, errcode.New(errcode.Conflict, "self-conflict is not allowed")
	}
	pa, err := s.store.GetPackageByName(ctx, a)
	if err != nil {
		return nil, errcode.New(errcode.NotFound, "package not found: "+a)
	}
	pb, err := s.store.GetPackageByName(ctx, b)
	if err != nil {
		return nil, errcode.New(errcode.NotFound, "package not found: "+b)
	}
	rule, err := s.store.CreateConflict(ctx, pa.ID, pb.ID, reason)
	if err != nil {
		if store.IsUniqueViolation(err) {
			return nil, errcode.New(errcode.Conflict, "conflict rule already exists")
		}
		return nil, err
	}
	return rule, nil
}
