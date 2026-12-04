package pages

import (
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"mime"
	"os"
	"path"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"home-v4/backend/services/db"
	"home-v4/backend/services/domain_page/files"
	"home-v4/backend/services/domain_page/git"
	store "home-v4/backend/store/domain_page"
)

//go:embed schema.sql
var Schema string

type Owner struct {
	ID   int64
	Name string
}

type Input struct {
	Slug    string `json:"slug"`
	Name    string `json:"name"`
	Source  string `json:"source"`
	Project string `json:"project"`
	Repo    string `json:"repo"`
	Ref     string `json:"ref"`
	Folder  string `json:"folder"`
	SPA     bool   `json:"spa"`
}

type Update struct {
	// the slug is the page's address, so a new one has to be free as well
	Slug    *string `json:"new_slug"`
	Name    *string `json:"name"`
	Source  *string `json:"source"`
	Project *string `json:"project"`
	Repo    *string `json:"repo"`
	Ref     *string `json:"ref"`
	Folder  *string `json:"folder"`
	SPA     *bool   `json:"spa"`
	Enabled *bool   `json:"enabled"`
}

type View struct {
	Slug      string `json:"slug"`
	Name      string `json:"name"`
	Source    string `json:"source"`
	Project   string `json:"project,omitempty"`
	Repo      string `json:"repo,omitempty"`
	Ref       string `json:"ref"`
	Folder    string `json:"folder"`
	SPA       bool   `json:"spa"`
	Enabled   bool   `json:"enabled"`
	Status    string `json:"status"`
	Path      string `json:"path"`
	URL       string `json:"url,omitempty"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

type Availability struct {
	Slug      string `json:"slug"`
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
}

type Asset struct {
	Status      int
	ContentType string
	Size        int64
	ETag        string
	Modified    time.Time
	Body        io.ReadCloser
	Redirect    string
}

const (
	SourceGit      = "git"
	SourceFiles    = "files"
	baseURLEnv     = "PAGES_BASE_URL"
	maxName        = 100
	maxFolder      = 1024
	indexFile      = "index.html"
	notFoundFile   = "404.html"
	statusOK       = "ok"
	statusMissing  = "source_missing"
	statusDisabled = "disabled"
	uniqueFailure  = "UNIQUE constraint failed"
	defaultType    = "application/octet-stream"
)

var slugPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

var (
	ErrInvalidSlug    = errors.New("invalid page slug")
	ErrInvalidInput   = errors.New("invalid page input")
	ErrSlugTaken      = errors.New("page slug already taken")
	ErrNotFound       = errors.New("page not found")
	ErrSourceNotFound = errors.New("page source not found")
)

// The two columns were called name and title, which said the opposite of what
// they hold: the address is the slug, the label is the name. A schema file
// cannot rename a column that is already there, so the old spelling is carried
// over once.
func Setup() error {
	var old int
	err := db.DB.QueryRow(
		"SELECT count(*) FROM pragma_table_info('pages') WHERE name = 'title'",
	).Scan(&old)
	if err != nil || old == 0 {
		return err
	}

	_, err = db.DB.Exec(`
		ALTER TABLE pages RENAME COLUMN name TO slug;
		ALTER TABLE pages RENAME COLUMN title TO name;`)
	return err
}

func Check(raw string) Availability {
	slug := strings.TrimSpace(raw)
	result := Availability{Slug: slug}

	switch {
	case !validSlug(slug):
		result.Reason = "invalid"
	default:
		if _, err := store.PageBySlug(db.DB, slug); err == nil {
			result.Reason = "taken"
		} else {
			result.Available = true
		}
	}

	return result
}

func List(owner Owner) ([]View, error) {
	pages, err := store.PagesByOwner(db.DB, owner.ID)
	if err != nil {
		return nil, err
	}

	views := make([]View, 0, len(pages))
	for i := range pages {
		views = append(views, view(&pages[i]))
	}

	return views, nil
}

func Create(owner Owner, in Input) (*View, error) {
	slug := strings.TrimSpace(in.Slug)
	if !validSlug(slug) {
		return nil, ErrInvalidSlug
	}

	page := store.Page{OwnerID: owner.ID, Slug: slug, Enabled: true, SPA: in.SPA}
	if err := applySource(owner, &page, in.Source, in.Project, in.Repo, in.Ref, in.Folder); err != nil {
		return nil, err
	}
	name, err := cleanName(in.Name)
	if err != nil {
		return nil, err
	}
	page.Name = name

	if err := store.CreatePage(db.DB, page); err != nil {
		if strings.Contains(err.Error(), uniqueFailure) {
			return nil, ErrSlugTaken
		}
		return nil, err
	}

	return bySlug(owner, slug)
}

func Edit(owner Owner, slug string, in Update) (*View, error) {
	page, err := ownPage(owner, slug)
	if err != nil {
		return nil, err
	}

	if in.Slug != nil {
		wanted := strings.TrimSpace(*in.Slug)
		if !validSlug(wanted) {
			return nil, ErrInvalidSlug
		}
		page.Slug = wanted
	}
	if in.Name != nil {
		if page.Name, err = cleanName(*in.Name); err != nil {
			return nil, err
		}
	}
	if in.SPA != nil {
		page.SPA = *in.SPA
	}
	if in.Enabled != nil {
		page.Enabled = *in.Enabled
	}

	if in.Source != nil || in.Project != nil || in.Repo != nil || in.Ref != nil || in.Folder != nil {
		source := page.Source
		project, repo := deref(page.Project), deref(page.Repo)
		ref, folder := page.Ref, page.Folder
		if in.Source != nil {
			source = *in.Source
		}
		if in.Project != nil {
			project = *in.Project
		}
		if in.Repo != nil {
			repo = *in.Repo
		}
		if in.Ref != nil {
			ref = *in.Ref
		}
		if in.Folder != nil {
			folder = *in.Folder
		}
		if err := applySource(owner, page, source, project, repo, ref, folder); err != nil {
			return nil, err
		}
	}

	if err := store.UpdatePage(db.DB, *page); err != nil {
		if strings.Contains(err.Error(), uniqueFailure) {
			return nil, ErrSlugTaken
		}
		return nil, err
	}

	return bySlug(owner, page.Slug)
}

func Delete(owner Owner, slug string) error {
	page, err := ownPage(owner, slug)
	if err != nil {
		return err
	}

	return store.DeletePage(db.DB, owner.ID, page.ID)
}

func Resolve(slug, rest string) (*Asset, error) {
	page, err := store.PageBySlug(db.DB, slug)
	if err != nil || !page.Enabled {
		return nil, ErrNotFound
	}

	rel := strings.TrimPrefix(path.Clean("/"+rest), "/")
	wantsDir := rest == "" || strings.HasSuffix(rest, "/")

	target := rel
	if wantsDir {
		target = path.Join(rel, indexFile)
	}

	asset, err := open(page, target)
	switch {
	case err == nil:
		return asset, nil
	case errors.Is(err, errIsDir) && !wantsDir:
		return &Asset{Redirect: "/" + page.Name + "/" + rel + "/"}, nil
	case !errors.Is(err, ErrNotFound) && !errors.Is(err, errIsDir):
		return nil, err
	}

	if page.SPA {
		if asset, err := open(page, indexFile); err == nil {
			return asset, nil
		}
	}
	if asset, err := open(page, notFoundFile); err == nil {
		asset.Status = 404
		return asset, nil
	}

	return nil, ErrNotFound
}

var errIsDir = errors.New("is a directory")

func open(page *store.Page, rel string) (*Asset, error) {
	full := strings.TrimPrefix(path.Join(page.Folder, rel), "/")

	switch page.Source {
	case SourceGit:
		if page.RepoID == nil {
			return nil, ErrNotFound
		}
		file, err := git.OpenFile(*page.RepoID, page.Ref, full)
		switch {
		case errors.Is(err, git.ErrNotABlob):
			return nil, errIsDir
		case errors.Is(err, git.ErrNotFound), errors.Is(err, git.ErrRefNotFound):
			return nil, ErrNotFound
		case err != nil:
			return nil, err
		}
		return &Asset{Status: 200, ContentType: contentType(full), Size: file.Size, ETag: `"` + file.Hash + `"`, Body: file.Body}, nil

	case SourceFiles:
		download, err := files.Open(files.Owner{ID: page.OwnerID, Name: page.OwnerName}, "/"+full)
		switch {
		case errors.Is(err, files.ErrIsDir):
			return nil, errIsDir
		case errors.Is(err, files.ErrNotFound), errors.Is(err, files.ErrInvalidPath), errors.Is(err, files.ErrNotDir):
			return nil, ErrNotFound
		case err != nil:
			return nil, err
		}
		info, err := download.File.Stat()
		if err != nil {
			download.File.Close()
			return nil, err
		}
		return &Asset{
			Status:      200,
			ContentType: contentType(full),
			Size:        info.Size(),
			ETag:        fmt.Sprintf(`"%x-%x"`, info.ModTime().UnixNano(), info.Size()),
			Modified:    info.ModTime(),
			Body:        download.File,
		}, nil
	}

	return nil, ErrNotFound
}

func applySource(owner Owner, page *store.Page, source, project, repo, ref, folder string) error {
	folder, err := cleanFolder(folder)
	if err != nil {
		return err
	}
	ref = strings.TrimSpace(ref)

	switch source {
	case SourceGit:
		if !git.ValidRef(ref) {
			return ErrInvalidInput
		}
		repoID, err := git.OwnedRepoID(git.Owner{ID: owner.ID, Name: owner.Name}, project, repo)
		if err != nil {
			return fmt.Errorf("%w: %w", ErrSourceNotFound, err)
		}
		page.RepoID = &repoID
		page.Ref = ref
	case SourceFiles:
		if _, err := files.List(files.Owner{ID: owner.ID, Name: owner.Name}, "/"+folder); err != nil {
			return fmt.Errorf("%w: %w", ErrSourceNotFound, err)
		}
		page.RepoID = nil
		page.Ref = ""
	default:
		return ErrInvalidInput
	}

	page.Source = source
	page.Folder = folder
	return nil
}

func ownPage(owner Owner, slug string) (*store.Page, error) {
	page, err := store.PageBySlug(db.DB, strings.TrimSpace(slug))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if page.OwnerID != owner.ID {
		return nil, ErrNotFound
	}

	return page, nil
}

func bySlug(owner Owner, slug string) (*View, error) {
	page, err := ownPage(owner, slug)
	if err != nil {
		return nil, err
	}

	v := view(page)
	return &v, nil
}

func view(p *store.Page) View {
	v := View{
		Slug:      p.Slug,
		Name:      p.Name,
		Source:    p.Source,
		Project:   deref(p.Project),
		Repo:      deref(p.Repo),
		Ref:       p.Ref,
		Folder:    p.Folder,
		SPA:       p.SPA,
		Enabled:   p.Enabled,
		Status:    statusOK,
		Path:      "/" + p.Slug + "/",
		CreatedAt: p.CreatedAt,
		UpdatedAt: p.UpdatedAt,
	}
	if p.Source == SourceGit && p.RepoID == nil {
		v.Status = statusMissing
	}
	if !p.Enabled {
		v.Status = statusDisabled
	}
	v.URL = URL(p.Slug)

	return v
}

// URL is where a page can be reached. With a pages host configured that is a
// name of its own; without one the main host serves it under /page/.
func URL(slug string) string {
	base := strings.TrimRight(os.Getenv(baseURLEnv), "/")
	if base == "" {
		return "/page/" + slug + "/"
	}

	return base + "/" + slug + "/"
}

func validSlug(slug string) bool {
	return slugPattern.MatchString(slug) && !strings.Contains(slug, "..")
}

func cleanName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if !utf8.ValidString(name) || utf8.RuneCountInString(name) > maxName || strings.ContainsAny(name, "\x00\n\r") {
		return "", ErrInvalidInput
	}

	return name, nil
}

func cleanFolder(raw string) (string, error) {
	if len(raw) > maxFolder || !utf8.ValidString(raw) || strings.ContainsAny(raw, "\x00\n\r") {
		return "", ErrInvalidInput
	}

	return strings.TrimPrefix(path.Clean("/"+strings.TrimSpace(raw)), "/"), nil
}

func contentType(rel string) string {
	if value := mime.TypeByExtension(strings.ToLower(path.Ext(rel))); value != "" {
		return value
	}

	return defaultType
}

func deref(value *string) string {
	if value == nil {
		return ""
	}

	return *value
}
