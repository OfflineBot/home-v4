package calendar

import (
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"home-v4/backend/services/auth"
	"home-v4/backend/services/db"
	store "home-v4/backend/store/domain_page"
)

// Categories and how they are shared. A user names their own categories by
// id and the ones others share with them as "s:<owner>:<id>", so every
// function here takes that key and the user who uses it.

const sharedPrefix = "s:"

// categoryKey is how userID names a category: their own by its id, someone
// else's as "s:<owner>:<id>".
func categoryKey(userID int64, ref store.CategoryRef) string {
	if ref.Owner == userID {
		return ref.ID
	}

	return sharedPrefix + strconv.FormatInt(ref.Owner, 10) + ":" + ref.ID
}

func parseCategoryKey(userID int64, key string) (store.CategoryRef, bool) {
	rest, shared := strings.CutPrefix(key, sharedPrefix)
	if !shared {
		return store.CategoryRef{Owner: userID, ID: key}, key != ""
	}

	owner, id, ok := strings.Cut(rest, ":")
	ownerID, err := strconv.ParseInt(owner, 10, 64)
	if !ok || err != nil || id == "" || ownerID == userID {
		return store.CategoryRef{}, false
	}

	return store.CategoryRef{Owner: ownerID, ID: id}, true
}

// access says whether userID sees the category and whether they may put
// things into it or take them out.
func access(userID int64, ref store.CategoryRef) (visible, editable bool, err error) {
	if ref.Owner == userID {
		_, err := store.CalendarCategoryByID(db.DB, userID, ref.ID)
		if errors.Is(err, sql.ErrNoRows) {
			return false, false, nil
		}
		return err == nil, err == nil, err
	}

	share, err := store.CalendarShareFor(db.DB, ref.Owner, ref.ID, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}

	return true, share.CanEdit, nil
}

// Categories are the user's own categories, each with whom it is shared,
// followed by the ones others share with them.
func Categories(userID int64) ([]Category, error) {
	if err := ensureTimetableCategory(userID); err != nil {
		return nil, err
	}

	own, err := store.CalendarCategories(db.DB, userID)
	if err != nil {
		return nil, err
	}

	shared, err := store.SharedCalendarCategories(db.DB, userID)
	if err != nil {
		return nil, err
	}

	list := make([]Category, 0, len(own)+len(shared))
	for _, c := range own {
		shares, err := store.CalendarShares(db.DB, userID, c.ID)
		if err != nil {
			return nil, err
		}

		list = append(list, Category{
			ID: c.ID, Name: c.Name, Color: c.Color, Source: c.Source, Hidden: c.Hidden,
			Owned: true, CanEdit: true, Shares: shares,
		})
	}
	for _, c := range shared {
		list = append(list, Category{
			ID:       categoryKey(userID, store.CategoryRef{Owner: c.OwnerID, ID: c.ID}),
			Name:     c.Name,
			Color:    c.Color,
			Source:   c.Source,
			Hidden:   c.Hidden,
			CanEdit:  c.CanEdit,
			SharedBy: c.OwnerName,
		})
	}

	return list, nil
}

func categoryFor(userID int64, key string) (*Category, error) {
	list, err := Categories(userID)
	if err != nil {
		return nil, err
	}

	for i := range list {
		if list[i].ID == key {
			return &list[i], nil
		}
	}

	return nil, ErrNotFound
}

// SaveCategory writes one of the user's own categories. For a category
// someone shares with them only the hidden switch is theirs to set, so that
// is all it changes.
func SaveCategory(userID int64, in CategoryInput) (*Category, error) {
	if ref, ok := parseCategoryKey(userID, in.ID); ok && ref.Owner != userID {
		err := store.SetCalendarShareHidden(db.DB, ref.Owner, ref.ID, userID, in.Hidden)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		if err != nil {
			return nil, err
		}

		return categoryFor(userID, in.ID)
	}

	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > maxName || !colorPattern.MatchString(in.Color) {
		return nil, ErrInvalidCategory
	}

	category := store.CalendarCategory{ID: in.ID, Name: name, Color: in.Color, Hidden: in.Hidden}
	if category.ID == "" {
		category.ID = newID()
	} else {
		existing, err := store.CalendarCategoryByID(db.DB, userID, category.ID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		category.Source = existing.Source
	}

	if err := store.SaveCalendarCategory(db.DB, userID, category); err != nil {
		return nil, err
	}

	return categoryFor(userID, category.ID)
}

// DeleteCategory deletes one of the user's own categories with everything
// that is in no other category. On a shared one it ends the share for this
// user only: the category and its entries stay with their owner.
func DeleteCategory(userID int64, key string) error {
	ref, ok := parseCategoryKey(userID, key)
	if !ok {
		return ErrNotFound
	}

	if ref.Owner != userID {
		err := store.DeleteCalendarShare(db.DB, ref.Owner, ref.ID, userID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}

	category, err := store.CalendarCategoryByID(db.DB, userID, ref.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if category.Source != "" {
		return ErrProtected
	}

	return store.DeleteCalendarCategory(db.DB, userID, ref.ID)
}

// ShareCategory gives another user a view of one of the owner's categories,
// or changes whether they may edit it. The timetable is synced per user and
// stays private.
func ShareCategory(ownerID int64, id, userName string, canEdit bool) (*Category, error) {
	category, err := store.CalendarCategoryByID(db.DB, ownerID, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if category.Source != "" {
		return nil, ErrProtected
	}

	user, err := findUser(userName)
	if err != nil {
		return nil, err
	}
	if user == nil || user.ID == ownerID {
		return nil, ErrUnknownUser
	}

	if err := store.SetCalendarShare(db.DB, ownerID, id, user.ID, canEdit); err != nil {
		return nil, err
	}

	return categoryFor(ownerID, id)
}

func findUser(name string) (*auth.User, error) {
	user, err := auth.FindUser(strings.TrimSpace(name))
	if errors.Is(err, auth.ErrUnknownUser) {
		return nil, ErrUnknownUser
	}

	return user, err
}

func UnshareCategory(ownerID int64, id, userName string) (*Category, error) {
	user, err := findUser(userName)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, ErrUnknownUser
	}

	err = store.DeleteCalendarShare(db.DB, ownerID, id, user.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	return categoryFor(ownerID, id)
}

// ResolveCategory finds a category the user may write to by its id or, for
// automations, by its name (case ignored). The timetable is never one.
func ResolveCategory(userID int64, keyOrName string) (string, error) {
	list, err := Categories(userID)
	if err != nil {
		return "", err
	}

	want := strings.TrimSpace(keyOrName)
	for _, pass := range []func(Category) bool{
		func(c Category) bool { return c.ID == want },
		func(c Category) bool { return strings.EqualFold(c.Name, want) },
	} {
		for _, c := range list {
			if pass(c) && c.CanEdit && c.Source == "" {
				return c.ID, nil
			}
		}
	}

	return "", ErrInvalidCategory
}

func ensureTimetableCategory(userID int64) error {
	return store.EnsureCalendarCategory(db.DB, userID, store.CalendarCategory{
		ID:     timetableCategoryID,
		Name:   timetableName,
		Color:  timetableColor,
		Source: Timetable,
	})
}
