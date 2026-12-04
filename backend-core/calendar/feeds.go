package calendar

import (
	store "home-v4/core/calendar/store"
	"home-v4/core/db"
)

// A feed is a stream of events some other backend writes into the calendar:
// the timetable today, a work roster tomorrow. It declares itself once at
// startup, so a backend that only reads the calendar knows the feed's name and
// colour without being linked against whatever fills it. These five calls are
// the whole seam a new backend needs.
type Feed = store.CalendarFeed

func DeclareFeed(feed Feed) error {
	return store.SaveCalendarFeed(db.DB, feed)
}

func Feeds() ([]Feed, error) {
	return store.CalendarFeeds(db.DB)
}

// FeedUsers are the users who configured the feed, which is what a sync job
// walks through.
func FeedUsers(source string) ([]int64, error) {
	return store.CalendarSourceUsers(db.DB, source)
}

// FeedConfig is the one value a feed keeps per user, such as a course id. Nil
// means the user has not set the feed up.
func FeedConfig(userID int64, source string) (*string, error) {
	return store.CalendarSource(db.DB, userID, source)
}

func SetFeedConfig(userID int64, source, value string) error {
	return store.SetCalendarSource(db.DB, userID, source, value)
}

func ClearFeedConfig(userID int64, source string) error {
	return store.DeleteCalendarSource(db.DB, userID, source)
}

// ReplaceFeedEvents swaps everything the feed holds for this user, so a run
// that lost an event drops it here as well.
func ReplaceFeedEvents(userID int64, source string, events []Event) error {
	return store.ReplaceAllCalendarEvents(db.DB, userID, source, events)
}

func feedSources() ([]string, error) {
	feeds, err := Feeds()
	if err != nil {
		return nil, err
	}

	sources := make([]string, 0, len(feeds))
	for i := range feeds {
		sources = append(sources, feeds[i].Source)
	}

	return sources, nil
}
