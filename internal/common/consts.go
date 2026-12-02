package common

const (
	CONFIGFILE   = "termreader.conf"
	LASTFILE     = "last"
	DBFILE       = "book.db"
	DBCOLLECTION = "books"
	VENDOR       = ".rionnag"
	APPNAME      = "termreader"
)

// The names of the program's files before it was renamed from termfb2 to
// termreader. They are still read where the new names are not there.
const (
	OLDAPPNAME    = "termfb2"
	OLDCONFIGFILE = "termfb2.conf"
)

const (
	FIELD_AUTHOR    = "author"
	FIELD_TITLE     = "title"
	FIELD_ADDED     = "added"
	FIELD_COMPLETED = "completed"
	FIELD_GENRE     = "genre"
	FIELD_LANGUAGE  = "language"
	FIELD_PERCENT   = "percent"
	FIELD_SEQUENCE  = "sequence"
	FIELD_FILEPATH  = "filepath"
)
