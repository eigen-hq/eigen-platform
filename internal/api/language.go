package api

import (
	"context"
	"net/http"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// learnLanguage keeps the language someone's browser asks for on their
// account the first time they come by (E-1130), so what reaches them while
// they are away speaks it too. The first admin's becomes the company's: it
// is spoken to whoever has not come by yet. Later both change only when
// somebody says so.
func (s *Server) learnLanguage(r *http.Request, c *Caller) error {
	reads := cell.LanguageOf(r.Header.Get("Accept-Language"))
	if reads == "" || c.Via != "" || c.Role == RoleAgent || c.Support != "" {
		return nil
	}
	if c.Language == "" {
		if err := s.Identity.SetLanguage(r.Context(), c.Username, reads); err != nil {
			return err
		}
		c.Language = reads
	}
	if c.Role != RoleAdmin {
		return nil
	}
	if has, err := cell.ReadCompanyLanguage(r.Context(), s.Kube); err != nil || has != "" {
		return err
	}
	if err := s.patchConfig(r.Context(), cell.Company, map[string]string{"language": c.Language}); err != nil {
		return err
	}
	return s.EnsureCompany(r.Context())
}

// EnsureCompany has the sign-in pages and their mails speak for the company:
// they show its name and speak its language where nobody's own is known.
func (s *Server) EnsureCompany(ctx context.Context) error {
	name, err := cell.ReadCompany(ctx, s.Kube)
	if err != nil {
		return err
	}
	language, err := cell.ReadCompanyLanguage(ctx, s.Kube)
	if err != nil {
		return err
	}
	return s.Identity.EnsureCompany(ctx, name, language)
}
