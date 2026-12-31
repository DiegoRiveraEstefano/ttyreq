package application

import (
	"fmt"
	"strings"

	"github.com/DiegoRiveraEstefano/ttyreq/internal/domain"
	"github.com/DiegoRiveraEstefano/ttyreq/internal/infrastructure/storage"
)

// RequestService manages request CRUD, cloning, moving, renaming, and filtering.
type RequestService struct {
	repo domain.WorkspaceRepository
}

// NewRequestService constructs a RequestService.
func NewRequestService(repo domain.WorkspaceRepository) *RequestService {
	return &RequestService{repo: repo}
}

func (s *RequestService) ListRequests(orgSlug, projectSlug string) ([]*domain.Request, error) {
	return s.repo.ListRequests(orgSlug, projectSlug)
}

func (s *RequestService) GetRequest(orgSlug, projectSlug, relID string) (*domain.Request, error) {
	return s.repo.GetRequest(orgSlug, projectSlug, relID)
}

func (s *RequestService) CreateRequest(orgSlug, projectSlug, folder, name string, method domain.HTTPMethod, url string) (*domain.Request, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("%w: request name cannot be empty", domain.ErrValidation)
	}
	if method == "" {
		method = domain.MethodGET
	}
	req := &domain.Request{
		OrgSlug:     orgSlug,
		ProjectSlug: projectSlug,
		Folder:      strings.Trim(strings.ReplaceAll(folder, "\\", "/"), "/"),
		Slug:        storage.Slugify(name),
		Name:        name,
		Method:      method,
		URL:         url,
		Auth:        domain.AuthConfig{Type: domain.AuthInherit},
		Body:        domain.BodyConfig{Type: domain.BodyNone},
	}
	if err := s.repo.SaveRequest(req); err != nil {
		return nil, err
	}
	return req, nil
}

func (s *RequestService) SaveRequest(req *domain.Request) error {
	return s.repo.SaveRequest(req)
}

func (s *RequestService) DeleteRequest(orgSlug, projectSlug, relID string) error {
	return s.repo.DeleteRequest(orgSlug, projectSlug, relID)
}

func (s *RequestService) CloneRequest(orgSlug, projectSlug, relID, newName string) (*domain.Request, error) {
	return s.repo.CloneRequest(orgSlug, projectSlug, relID, newName)
}

func (s *RequestService) MoveRequest(srcOrg, srcProject, relID, dstOrg, dstProject, dstFolder, newSlug string) (*domain.Request, error) {
	return s.repo.MoveRequest(srcOrg, srcProject, relID, dstOrg, dstProject, dstFolder, newSlug)
}

func (s *RequestService) RenameRequest(orgSlug, projectSlug, relID, newName string) (*domain.Request, error) {
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return nil, fmt.Errorf("%w: request name cannot be empty", domain.ErrValidation)
	}
	req, err := s.repo.GetRequest(orgSlug, projectSlug, relID)
	if err != nil {
		return nil, err
	}
	req.Name = newName
	newSlug := storage.Slugify(newName)
	if newSlug == req.Slug {
		if err := s.repo.SaveRequest(req); err != nil {
			return nil, err
		}
		return req, nil
	}
	moved, err := s.repo.MoveRequest(orgSlug, projectSlug, relID, orgSlug, projectSlug, req.Folder, newSlug)
	if err != nil {
		return nil, err
	}
	moved.Name = newName
	if err := s.repo.SaveRequest(moved); err != nil {
		return nil, err
	}
	return moved, nil
}

// FilterRequests filters requests by free-text query (supporting #tag tokens), method, tag, and folder.
func FilterRequests(requests []*domain.Request, filter domain.RequestFilter) []*domain.Request {
	var textTerms []string
	var tagTerms []string
	if filter.Tag != "" {
		tagTerms = append(tagTerms, strings.ToLower(strings.TrimPrefix(filter.Tag, "#")))
	}
	for _, tok := range strings.Fields(filter.Query) {
		if strings.HasPrefix(tok, "#") && len(tok) > 1 {
			tagTerms = append(tagTerms, strings.ToLower(strings.TrimPrefix(tok, "#")))
		} else {
			textTerms = append(textTerms, strings.ToLower(tok))
		}
	}

	var out []*domain.Request
	for _, r := range requests {
		if filter.Method != "" && r.Method != filter.Method {
			continue
		}
		if filter.Folder != "" && !strings.HasPrefix(r.Folder, filter.Folder) {
			continue
		}
		if len(tagTerms) > 0 && !matchesTags(r.Tags, tagTerms) {
			continue
		}
		if len(textTerms) > 0 && !matchesText(r, textTerms) {
			continue
		}
		out = append(out, r)
	}
	return out
}

func matchesTags(reqTags []string, required []string) bool {
	tagSet := make(map[string]bool, len(reqTags))
	for _, t := range reqTags {
		tagSet[strings.ToLower(t)] = true
	}
	for _, need := range required {
		if !tagSet[need] {
			return false
		}
	}
	return true
}

func matchesText(r *domain.Request, terms []string) bool {
	haystack := strings.ToLower(strings.Join([]string{
		r.Name,
		r.Slug,
		r.Folder,
		r.URL,
		r.Description,
		string(r.Method),
		strings.Join(r.Tags, " "),
	}, " "))
	for _, term := range terms {
		if !strings.Contains(haystack, term) {
			return false
		}
	}
	return true
}
