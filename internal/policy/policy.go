package policy

import (
	"os"
	"path/filepath"
	"strings"

	"taskos/internal/domain"
)

type Policy struct{ Roots []string }

func Canonical(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(abs)
}
func Within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) && !filepath.IsAbs(rel)
}
func (p Policy) Repository(path string) (string, error) {
	real, err := Canonical(path)
	if err != nil {
		return "", domain.E("INVALID_ARGUMENT", "repository does not exist")
	}
	info, err := os.Stat(real)
	if err != nil || !info.IsDir() {
		return "", domain.E("INVALID_ARGUMENT", "repository must be a directory")
	}
	for _, root := range p.Roots {
		base, e := Canonical(root)
		if e == nil && Within(base, real) {
			// M0 accepts a repository root, not arbitrary subdirectories or
			// worktrees whose .git indirection may refer outside the grant.
			git, e := os.Lstat(filepath.Join(real, ".git"))
			if e == nil && git.IsDir() && git.Mode()&os.ModeSymlink == 0 {
				return real, nil
			}
			return "", domain.E("PERMISSION_DENIED", "M0 requires a repository root with a local .git directory")
		}
	}
	return "", domain.E("PERMISSION_DENIED", "repository is outside configured allowed roots")
}
func (p Policy) Input(in domain.Input) (domain.Input, error) {
	in.Goal = strings.TrimSpace(in.Goal)
	if len(in.Goal) == 0 || len(in.Goal) > 2000 {
		return in, domain.E("INVALID_ARGUMENT", "goal must contain 1 to 2000 bytes")
	}
	repo, err := p.Repository(in.Repository)
	if err != nil {
		return in, err
	}
	in.Repository = repo
	if in.Budget == 0 {
		in.Budget = 2
	}
	if in.Budget < 2 || in.Budget > 20 {
		return in, domain.E("INVALID_ARGUMENT", "activity budget must be between 2 and 20")
	}
	return in, nil
}
