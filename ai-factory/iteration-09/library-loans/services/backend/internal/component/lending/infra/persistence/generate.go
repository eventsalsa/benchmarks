package persistence

//go:generate go run eventsalsa.dev/store/cmd/eventmap-gen -input ../../domain/events/v1 -output . -package persistence -custom PatronRegistered.Email,PatronRegistered.Phone,PatronContactUpdated.Email,PatronContactUpdated.Phone
//go:generate go run ./eventmapgenfix -output .
