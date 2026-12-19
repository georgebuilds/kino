package models

// FeedbackSubmission is the report the user composes in the feedback dialog.
// Theme and RouteName are only read when IncludeDiagnostics is true, and only
// after sanitizing them to fixed allowlists.
type FeedbackSubmission struct {
	Category           string `json:"category"`
	Message            string `json:"message"`
	Email              string `json:"email"`
	IncludeDiagnostics bool   `json:"includeDiagnostics"`
	Theme              string `json:"theme"`
	RouteName          string `json:"routeName"`
}

// FeedbackReceipt is returned after the relay confirms delivery.
type FeedbackReceipt struct {
	Reference string `json:"reference"`
}

// FeedbackDiagnostics is the complete, allowlisted set of app metadata that a
// feedback report may carry. It must never gain fields that could identify a
// file, a person, or any financial data (paths, account names, balances,
// payees, categories, budgets, import files, or raw error strings).
type FeedbackDiagnostics struct {
	AppVersion    string `json:"appVersion"`
	BuildType     string `json:"buildType"`
	OS            string `json:"os"`
	Arch          string `json:"arch"`
	GoVersion     string `json:"goVersion"`
	WailsVersion  string `json:"wailsVersion"`
	SchemaVersion int    `json:"schemaVersion"`
	FileOpen      bool   `json:"fileOpen"`
	Theme         string `json:"theme"`
	RouteName     string `json:"routeName"`
}
