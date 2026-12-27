package persistence

//go:generate go tool eventmap-gen -input ../../domain/events -output . -package persistence -upcast JournalEntryPosted.v1->v2
