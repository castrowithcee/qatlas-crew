package api

// Methods that lend a connection the rights of root for its files: to list folders, to read and save files, to create,
// rename, move, copy and delete, for the trash, for undo and for permissions. They hold for no other connection and only
// for requests that ask for them. No command of qcrew uses them.
const (
	MethodSudoStart   = "files.sudo.start"   // SudoStart, SudoState
	MethodSudoAnswer  = "files.sudo.answer"  // SudoAnswer, SudoState
	MethodSudoState   = "files.sudo.state"   // SudoState
	MethodSudoConfirm = "files.sudo.confirm" // SudoConfirm
	MethodSudoStop    = "files.sudo.stop"
)

// How long sudo stays open: SudoStart.Keep.
const (
	SudoOnce           = "once" // for one action: a request that asks for it, and what follows a question of its answer
	SudoFiveMinutes    = "5m"
	SudoFifteenMinutes = "15m"
	SudoConnection     = "connection"
)

// What SudoState.Status says.
const (
	SudoClosed       = "closed"
	SudoAsksPassword = "password" // SudoAnswer with the password is needed
	SudoAsksConsent  = "consent"  // SudoAnswer without a password is needed
	SudoOpen         = "open"
)

// The error codes of requests with sudo.
const (
	CodeNoRights        = "no_rights"
	CodeSudoWrong       = "sudo_wrong"
	CodeSudoUnavailable = "sudo_unavailable"
	CodeSudoClosed      = "sudo_closed"
	// CodeSudoShared refuses a change with sudo that would go through folders where others may write. Nothing is
	// changed. The data of the error is a SudoShared, and after SudoConfirm the same request goes through.
	CodeSudoShared = "sudo_shared"
)

// SudoStart starts sudo, in place of what the connection had before. It is answered once sudo asks or fails.
type SudoStart struct {
	Keep string `json:"keep"`
}

// SudoAnswer answers the question of sudo. It is answered once sudo is open, asks again or fails.
type SudoAnswer struct {
	Password []byte `json:"password,omitempty"`
}

// SudoState is how sudo stands on the connection.
type SudoState struct {
	Status string `json:"status"`
	// Again says that sudo did not take the password before.
	Again bool   `json:"again,omitempty"`
	Keep  string `json:"keep,omitempty"`
	// LeftMS is the time until sudo ends, 0 for the end of the connection.
	LeftMS int64 `json:"left_ms,omitempty"`
}

// Why others may write in a folder: SharedFolder.Reason.
const (
	SharedOwner    = "owner"
	SharedEveryone = "everyone"
	SharedGroup    = "group"
	SharedEntry    = "entry"
	SharedUnknown  = "unknown"
)

// SudoShared asks for the consent to change something with sudo although others could put a link into the way.
type SudoShared struct {
	Question string         `json:"question"`
	Folders  []SharedFolder `json:"folders"`
	Total    int            `json:"total"`
}

// SharedFolder is a folder where somebody beside root and the user of the server may write.
type SharedFolder struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
	Name   string `json:"name,omitempty"`
}

// SudoConfirm gives the consent that a SudoShared asks for. It holds for all its folders until sudo ends.
type SudoConfirm struct {
	Question string `json:"question"`
}
