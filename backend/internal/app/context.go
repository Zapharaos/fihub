package app

type keyContext string

const (
	// ContextKeyUserID is used as key to add the user ID in the request context
	ContextKeyUserID keyContext = "user"
	// ContextKeySessionID is used as key to add the session ID (jti) of the JWT in the request context
	ContextKeySessionID keyContext = "session"
	// ContextKeyTokenID is used as key to add the ID of the personal access token in the context of the MCP requests
	ContextKeyTokenID keyContext = "token"
)
