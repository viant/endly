package http

const (
	//URLKey represents url key
	URLKey = "URL"
	//CookieKey represents cookie header key
	CookieKey = "Cookie"
	//ContentTypeKey represents content type header key
	ContentTypeKey = "Content-Type"
	//MethodKey represents http method key
	MethodKey = "Method"
	//BodyKey represents http body key
	BodyKey = "Body"
	// JSONRPCKey matches a JSON-RPC request independently of its top-level ID.
	JSONRPCKey = "JSONRPC"

	//DefaultRequestTemplate request template
	DefaultRequestTemplate = "%02d-req.json"
	//DefaultResponseTemplate response tempalte
	DefaultResponseTemplate = "%02d-resp.json"
)
