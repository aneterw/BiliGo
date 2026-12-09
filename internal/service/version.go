package service

// BuildID is stamped by main before the app runs, so the UI can show
// which binary is actually loaded (stale builds look identical).
var BuildID = "dev"