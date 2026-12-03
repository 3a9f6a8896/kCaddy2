package port

// Notifier is the event-notification port. Services call it instead of
// importing interfaces/http/ws directly (fix).
//
// The ws.Hub implements this interface; services receive it by injection.
type Notifier interface {
	// BroadcastSessionRevoked notifies WebSocket connections for the given
	// session token that the session has been invalidated.
	BroadcastSessionRevoked(sessionToken string)

	// BroadcastRowAppend notifies table subscribers that a new row was added.
	BroadcastRowAppend(tableTopic, rowID string)

	// BroadcastRowRemove notifies table subscribers that a row was removed.
	BroadcastRowRemove(tableTopic, rowID string)

	// BroadcastRecordPatch notifies subscribers that a record was updated.
	BroadcastRecordPatch(topic, recordID string)
}
