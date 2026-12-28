package http

// Names of HTTP request and response headers, including common de-facto,
// Cloudflare, CORS, security and W3C trace context headers. Not all are in the
// canonical form of [net/http.CanonicalHeaderKey], so use the methods of
// [net/http.Header] instead of indexing the map.
const (
	HeaderAccept              = "Accept"
	HeaderAcceptEncoding      = "Accept-Encoding"
	HeaderAllow               = "Allow"
	HeaderAuthorization       = "Authorization"
	HeaderContentDisposition  = "Content-Disposition"
	HeaderContentEncoding     = "Content-Encoding"
	HeaderContentLength       = "Content-Length"
	HeaderContentType         = "Content-Type"
	HeaderCookie              = "Cookie"
	HeaderSetCookie           = "Set-Cookie"
	HeaderIfModifiedSince     = "If-Modified-Since"
	HeaderLastModified        = "Last-Modified"
	HeaderLocation            = "Location"
	HeaderUpgrade             = "Upgrade"
	HeaderVary                = "Vary"
	HeaderWWWAuthenticate     = "WWW-Authenticate"
	HeaderXForwardedHost      = "X-Forwarded-Host"
	HeaderXForwardedFor       = "X-Forwarded-For"
	HeaderXForwardedProto     = "X-Forwarded-Proto"
	HeaderXForwardedProtocol  = "X-Forwarded-Protocol"
	HeaderXForwardedSsl       = "X-Forwarded-Ssl"
	HeaderXUrlScheme          = "X-Url-Scheme"
	HeaderXHTTPMethodOverride = "X-HTTP-Method-Override"
	HeaderXRealIP             = "X-Real-IP"
	HeaderXResponseTime       = "X-Response-Time"
	HeaderXPoweredBy          = "X-Powered-By"
	HeaderXRequestID          = "X-Request-ID"
	HeaderXRequestedWith      = "X-Requested-With"
	HeaderXSessionID          = "X-Session-ID"
	HeaderXTrackingID         = "X-Tracking-ID"
	HeaderXError              = "X-Error"
	HeaderXRuntime            = "X-Runtime"
	HeaderServer              = "Server"
	HeaderTrueClientIP        = "True-Client-Ip"
	HeaderOrigin              = "Origin"
	HeaderXReferer            = "X-Referer"
	HeaderUserAgent           = "User-Agent"

	// Cloudflare

	HeaderCloudflareIPCountry    = "Cf-Ipcountry"
	HeaderCloudflareRay          = "Cf-Ray"
	HeaderCloudflareConnectingIP = "Cf-Connecting-Ip"
	HeaderCloudflareVisitor      = "Cf-Visitor"

	// Access control

	HeaderAccessControlRequestMethod    = "Access-Control-Request-Method"
	HeaderAccessControlRequestHeaders   = "Access-Control-Request-Headers"
	HeaderAccessControlAllowOrigin      = "Access-Control-Allow-Origin"
	HeaderAccessControlAllowMethods     = "Access-Control-Allow-Methods"
	HeaderAccessControlAllowHeaders     = "Access-Control-Allow-Headers"
	HeaderAccessControlAllowCredentials = "Access-Control-Allow-Credentials"
	HeaderAccessControlExposeHeaders    = "Access-Control-Expose-Headers"
	HeaderAccessControlMaxAge           = "Access-Control-Max-Age"

	// Security

	HeaderStrictTransportSecurity         = "Strict-Transport-Security"
	HeaderXContentTypeOptions             = "X-Content-Type-Options"
	HeaderXXSSProtection                  = "X-XSS-Protection"
	HeaderXFrameOptions                   = "X-Frame-Options"
	HeaderContentSecurityPolicy           = "Content-Security-Policy"
	HeaderContentSecurityPolicyReportOnly = "Content-Security-Policy-Report-Only"
	HeaderXCSRFToken                      = "X-CSRF-Token"
	HeaderReferrerPolicy                  = "Referrer-Policy"

	// Telemetry

	HeaderTraceParent = "Traceparent"
	HeaderTraceState  = "Tracestate"
)
